import { FlateErrorCode, unzipSync } from 'fflate'

export function hasPasswordSpace(value: string) {
  return /\p{White_Space}/u.test(value)
}

// 仅检查已通过服务端校验的单行 CSV。逗号和双引号按字段边界匹配，不改写原文件。
function csvRows(text: string) {
  const fields = (line: string) => Array.from((line + ',').matchAll(/(?:"((?:[^"]|"")*)"|([^,]*)),/g), m => m[1] ?? m[2])
  const [header, ...lines] = text.split(/\r?\n/)
  const index = fields(header).findIndex(name => name.trim() === '密码')
  if (index < 0) return []
  const matches: number[] = []
  lines.forEach((line, i) => {
    if (hasPasswordSpace(fields(line)[index] ?? '')) matches.push(i + 2)
  })
  return matches
}

class SheetError extends Error {}
const zipErrors: number[] = [
  FlateErrorCode.InvalidZipData, FlateErrorCode.UnknownCompressionMethod, FlateErrorCode.InvalidUTF8,
  FlateErrorCode.UnexpectedEOF, FlateErrorCode.InvalidBlockType, FlateErrorCode.InvalidLengthLiteral, FlateErrorCode.InvalidDistance,
]

function sheetRows(bytes: Uint8Array) {
  const strings = 'xl/sharedStrings.xml'
  let sheet = ''
  let remaining = 16 << 20
  let files
  try {
    files = unzipSync(bytes, {
      filter({ name, originalSize }) {
        if (name !== strings && !(name.startsWith('xl/worksheets/') && name.endsWith('.xml'))) return false
        remaining -= originalSize
        if (name !== strings) sheet = name
        return remaining >= 0
      },
    })
  } catch (e) {
    if (e instanceof Error && 'code' in e && typeof e.code === 'number' && zipErrors.includes(e.code)) {
      throw new SheetError('本地 XLSX 解压失败')
    }
    throw e
  }
  if (remaining < 0) throw new SheetError('工作表和共享字符串解压后超过 16 MiB')
  if (!sheet) throw new SheetError('未找到 XLSX 工作表')
  const xml = (name: string) => {
    const doc = new DOMParser().parseFromString(new TextDecoder().decode(files[name]), 'application/xml')
    if (doc.querySelector('parsererror')) throw new SheetError('XLSX 中的 XML 格式异常')
    return doc
  }
  const text = (node: Element) => Array.from(node.querySelectorAll(':scope > t, :scope > r > t'), t => t.textContent).join('')
  const shared = files[strings] ? Array.from(xml(strings).querySelectorAll('si'), text) : []
  function value(cell: Element) {
    const type = cell.getAttribute('t')
    if (type === 'inlineStr') {
      const inline = cell.querySelector('is')
      return inline ? text(inline) : ''
    }
    const raw = cell.querySelector('v')?.textContent ?? ''
    if (type !== 's') return raw
    const item = shared[Number(raw)]
    if (item === undefined) throw new SheetError('XLSX 共享字符串引用无效')
    return item
  }
  const [header, ...rows] = xml(sheet).querySelectorAll('row')
  if (!header) throw new SheetError('未找到 XLSX 表头')
  const column = Array.from(header.children).find(cell => value(cell).trim() === '密码')?.getAttribute('r')?.[0]
  if (!column) return []
  const matches: number[] = []
  rows.forEach((row, i) => {
    const cell = row.querySelector('c[r="' + column + (i + 2) + '"]')
    if (cell && hasPasswordSpace(value(cell))) matches.push(i + 2)
  })
  return matches
}

export async function passwordSpaceNotice(file: File) {
  const incomplete = '，无法检查密码中的空格。可继续确认导入。'
  let data
  try {
    data = /\.csv$/i.test(file.name) ? await file.text() : await file.arrayBuffer()
  } catch (e) {
    if (e instanceof DOMException && ['NotReadableError', 'NotFoundError', 'SecurityError', 'AbortError'].includes(e.name)) {
      return '无法读取本地文件' + incomplete
    }
    throw e
  }
  let rows
  try {
    rows = typeof data === 'string' ? csvRows(data) : sheetRows(new Uint8Array(data))
  } catch (e) {
    if (e instanceof SheetError) return e.message + incomplete
    throw e
  }
  if (!rows.length) return ''
  const lines = '第 ' + rows.slice(0, 5).join('、') + ' 行'
  return lines + (rows.length > 5 ? '等共 ' + rows.length + ' 行' : '') + '的密码包含空格，请核对。'
}
