import { test } from 'node:test'
import assert from 'node:assert/strict'
import { example, generationPlan, generatorDraft, lengths, moveBlock, patternError, patternExample } from '../src/generator.ts'

const people = [
  { id: 1, hasAccount: false, hasPassword: false },
  { id: 2, hasAccount: true, hasPassword: false },
  { id: 3, hasAccount: false, hasPassword: true, credentialVersion: 2 },
  { id: 4, hasAccount: true, hasPassword: true },
]

test('随机账号和密码各默认 10 位，8 至 20 位可逐位选择，混合名单只补空项', () => {
  assert.deepEqual(lengths, [8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20])
  const draft = generatorDraft()
  const result = generationPlan(people, draft, [])
  assert.equal(result.count, 3)
  assert.equal(result.ready, 4)
  assert.deepEqual(result.body, {
    ids: [1, 2, 3, 4],
    account: { mode: 'random', length: 10, overwrite: false },
    password: { mode: 'random', length: 10, overwrite: false },
  })
  draft.account.length = 8
  draft.password.length = 20
  const { body } = generationPlan(people, draft, [])
  assert.equal(body.account.length, 8)
  assert.equal(body.password.length, 20)
})

test('仅生成学号账号时可选后缀，保留已有密码，切回全随机不携带后缀', () => {
  const draft = generatorDraft()
  draft.account.random = false
  draft.password.enabled = false
  for (const [input, suffix] of [['', ''], ['　 ', ''], ['  _2026　', '_2026']]) {
    draft.account.suffix = input
    const result = generationPlan(people, draft, [])
    assert.equal(result.count, 2)
    assert.equal(result.ready, 2)
    assert.equal(result.suffix, suffix)
    assert.deepEqual(result.body.account, { mode: 'student', suffix, overwrite: false })
    assert.equal(result.body.password, undefined)
  }
  draft.account.random = true
  assert.equal('suffix' in generationPlan(people, draft, []).body.account, false)
})

test('保留已填账号，密码可独立重设，未启用的规则不参与提交或覆盖计数', () => {
  const draft = generatorDraft()
  const original = [people[3]]
  const unchanged = generationPlan(original, draft, [])
  assert.equal(unchanged.count, 0)
  assert.equal(unchanged.body.account, undefined)
  assert.equal(unchanged.body.password, undefined)
  draft.account.enabled = false
  draft.account.overwrite = true
  draft.password.overwrite = true
  const plan = generationPlan(people, draft, [])
  assert.equal(plan.count, 4)
  assert.equal(plan.ready, 2)
  assert.equal(plan.resetAccounts, 0)
  assert.equal(plan.resetPasswords, 2)
  assert.equal(plan.body.account, undefined)
  assert.equal(plan.body.password.overwrite, true)
  assert.equal(plan.body.versions[3], 2)
  draft.password.enabled = false
  assert.equal(generationPlan(people, draft, []).count, 0)
})

test('方块左右移动保留示例与顺序，仅提交类型和分隔符', () => {
  const draft = generatorDraft()
  draft.password.random = false
  draft.password.separator = '-'
  const blocks = ['word', 'two', 'word'].map((type, i) => ({ type, sample: example(type, i) }))
  const after = moveBlock(blocks, 0, 2)
  assert.deepEqual(after, [blocks[1], blocks[2], blocks[0]])
  assert.deepEqual(moveBlock(after, 2, 0), blocks)
  const { body } = generationPlan([people[1]], draft, after.map(block => block.type))
  assert.deepEqual(body.password, { mode: 'pattern', blocks: ['two', 'word', 'word'], separator: '-', overwrite: false })
  assert.equal(body.account, undefined)
})

test('随机分隔符每个间隔只占一位，换一组会更新示例，提交只发送规则', () => {
  const blocks = ['two', 'two', 'two'].map((type, id) => ({ type, id }))
  const preview = patternExample(blocks, 'random', 0)
  assert.match(preview, /^\d{2}[-_#@]\d{2}[-_#@]\d{2}$/)
  assert.equal(patternError(preview), '')
  assert.notEqual(patternExample(blocks, 'random', 1)[2], preview[2])
  assert.equal(patternExample(blocks, '-', 0), '73-27-48')
  assert.equal(patternExample(blocks, '#', 0), '73#27#48')
  assert.equal(patternExample(blocks, '', 0), '732748')
  const draft = generatorDraft()
  draft.password.random = false
  draft.password.separator = 'random'
  assert.equal(generationPlan(people, draft, blocks.map(b => b.type)).body.password.separator, 'random')
})

test('易记组合按含分隔符的总长度校验，8 至 20 位均有效', () => {
  assert.ok(patternError(''))
  assert.ok(patternError('Meka#94'))
  assert.equal(patternError('Meka-#-A'), '')
  assert.equal(patternError(['word', 'two', 'symbol'].map(example).join('-')), '')
  assert.equal(patternError('MekaRafu4827Pivo7294'), '')
  assert.ok(patternError('MekaRafu4827Pivo@7294'))
})
