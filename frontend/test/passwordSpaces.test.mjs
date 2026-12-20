import { test } from 'node:test'
import assert from 'node:assert/strict'
import { zipSync } from 'fflate'
import { hasPasswordSpace, passwordSpaceNotice } from '../src/passwordSpaces.ts'

const csv = text => new File([text], '名单.CSV')

test('仅密码实际包含空白时提醒，含两端、中间和纯空白', () => {
  for (const value of ['', 'secret', 'x,y"z']) assert.equal(hasPasswordSpace(value), false)
  for (const value of [' secret', 'secret ', 'a b', '  ', 'a　b', 'a\tb']) assert.equal(hasPasswordSpace(value), true)
})

test('只检查 CSV 密码列，兼容 BOM、调序、引号、逗号与空格，保留原文件', async () => {
  const text = '姓名,账号," 密码 ",学号,邮箱\r\n"张,同学",x y,normal,01,a@example.com\r\n'
    + '"李""同学",,"ex,am""ple ",02,b@example.com\r\n王同学,,,03,c@example.com\r\n'
  const file = csv('\uFEFF' + text)
  assert.equal(await passwordSpaceNotice(file), '第 3 行的密码包含空格，请核对。')
  assert.equal(await file.text(), text)
})

test('无密码列或密码缺失时保持安静，超出预览范围也检查且只列前五个行号', async () => {
  assert.equal(await passwordSpaceNotice(csv('姓名,学号,邮箱\n周 明,01,a@example.com')), '')
  assert.equal(await passwordSpaceNotice(csv('姓名,学号,邮箱,密码\n周 明,01,a@example.com')), '')
  const rows = Array.from({ length: 7 }, (_, i) => ' a b ,' + i + ',张,' + i + '@example.com')
  assert.equal(await passwordSpaceNotice(csv('密码,学号,姓名,邮箱\n' + rows.join('\n'))),
    '第 2、3、4、5、6 行等共 7 行的密码包含空格，请核对。')
})

test('本地读取失败明确提示，不阻止已通过校验的名单继续导入', async () => {
  const unreadable = async () => { throw new DOMException('failed', 'NotReadableError') }
  for (const file of [{ name: 'a.csv', text: unreadable }, { name: 'b.xlsx', arrayBuffer: unreadable }]) {
    assert.match(await passwordSpaceNotice(file), /无法读取本地文件.*可继续确认导入/)
  }
})

test('损坏的 ZIP、工作表缺失和解压超限不能当作密码无空格', async () => {
  const scan = bytes => passwordSpaceNotice(new File([bytes], '名单.xlsx'))
  assert.match(await scan('broken zip'), /解压失败.*可继续确认导入/)
  assert.match(await scan(zipSync({})), /未找到 XLSX 工作表.*可继续确认导入/)
  const large = zipSync({ 'xl/worksheets/sheet1.xml': new Uint8Array((16 << 20) + 1) })
  assert.match(await scan(large), /超过 16 MiB.*可继续确认导入/)
})

test('本地检查不吞掉与读取、解压无关的异常', async () => {
  for (const failure of [new TypeError('bug'), new DOMException('bug', 'InvalidStateError')]) {
    await assert.rejects(passwordSpaceNotice({ name: 'a.csv', text: async () => { throw failure } }), error => error === failure)
  }
})
