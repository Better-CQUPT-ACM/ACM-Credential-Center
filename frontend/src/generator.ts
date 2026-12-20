import type { Participant } from './roster'

export const lengths = Array.from({ length: 13 }, (_, i) => i + 8)
export const blockTypes = {
  word: '可读音节', digits: '4 位数字', two: '2 位数字', upper: '4 位大写',
  lower: '4 位小写', cap: '1 位大写', symbol: '1 位符号',
}
export type BlockType = keyof typeof blockTypes
export const separators = ['-', '_', '#', '@']

// 只用虚构样例演示排列。提交时仅发送类型和顺序。
const samples = {
  word: ['Meka', 'Rafu', 'Pivo', 'Tanu', 'Dori'],
  digits: ['7382', '2796', '4827', '9274', '7639'],
  two: ['73', '27', '48', '92', '76'],
  upper: ['BHRD', 'KVXF', 'JPQN', 'EGWT', 'ANFX'],
  lower: ['huvq', 'wtkr', 'jspg', 'dybm', 'cxre'],
  cap: ['B', 'K', 'J', 'E', 'A'],
  symbol: ['!', '#', '%', '@', '?', '&'],
}
export function example(type: BlockType, index: number) {
  const values = samples[type]
  return values[index % values.length]
}

export function patternExample(blocks: { type: BlockType; id: number }[], separator: string, roll: number) {
  return blocks.map(({ type, id }, index) => {
    const gap = separator === 'random' ? separators[(roll + index) % separators.length] : separator
    return (index ? gap : '') + example(type, id + roll)
  }).join('')
}

export function moveBlock<T>(blocks: T[], from: number, to: number) {
  const result = blocks.slice()
  result.splice(to, 0, ...result.splice(from, 1))
  return result
}

export function patternError(combination: string) {
  return lengths.includes(combination.length) ? '' : '组合密码须为 8 至 20 位，含分隔符。'
}

export function generatorDraft() {
  return {
    account: { enabled: true, random: true, length: 10, suffix: '', overwrite: false },
    password: { enabled: true, random: true, length: 10, separator: '', overwrite: false },
  }
}

export function generationPlan(people: Participant[], { account, password }: ReturnType<typeof generatorDraft>, blocks: BlockType[]) {
  let accounts = 0, passwords = 0, count = 0, ready = 0
  for (const row of people) {
    if (row.hasAccount) accounts++
    if (row.hasPassword) passwords++
    if ((account.enabled && (!row.hasAccount || account.overwrite))
      || (password.enabled && (!row.hasPassword || password.overwrite))) count++
    if ((row.hasAccount || account.enabled) && (row.hasPassword || password.enabled)) ready++
  }
  const resetAccounts = account.enabled && account.overwrite ? accounts : 0
  const resetPasswords = password.enabled && password.overwrite ? passwords : 0
  const suffix = account.suffix.trim()
  return {
    count, ready, existing: { account: accounts, password: passwords }, resetAccounts, resetPasswords, suffix,
    body: {
      ids: people.map(row => row.id),
      ...((resetAccounts || resetPasswords) && { versions: Object.fromEntries(people.map(row => [row.id, row.credentialVersion])) }),
      account: account.enabled && (accounts < people.length || account.overwrite) ? {
        ...(account.random ? { mode: 'random', length: account.length } : { mode: 'student', suffix }),
        overwrite: resetAccounts > 0,
      } : undefined,
      password: password.enabled && (passwords < people.length || password.overwrite) ? {
        ...(password.random ? { mode: 'random', length: password.length } : { mode: 'pattern', blocks, separator: password.separator }),
        overwrite: resetPasswords > 0,
      } : undefined,
    },
  }
}
