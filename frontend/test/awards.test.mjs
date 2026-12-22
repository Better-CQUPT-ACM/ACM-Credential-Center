import { test } from 'node:test'
import assert from 'node:assert/strict'
import { awardBatch, awardSummary, listRequest, mailSubmission } from '../src/mail.ts'

function awards(ids = ['001', 'A2', 'a2']) {
  return listRequest('award', ids.map((studentId, i) => ({ id: 50 - i, studentId, email: 'same@example.org' })), 'add')
}

test('统一填写 30 人，逐人调整后按去除首尾空白的奖项汇总，与提交顺序一致', () => {
  const plan = awards(Array.from({ length: 30 }, (_, i) => String(i)))
  const batch = awardBatch(plan.recipients, '  一等奖　', false)
  assert.equal(batch.count, 30)
  assert.equal(batch.overwritten, 0)
  assert.equal(awardSummary(plan.recipients).missing, 30)
  batch.apply()
  plan.recipients[1].detail = '二等奖'
  plan.recipients[2].detail = ' 一等奖 '
  const summary = awardSummary(plan.recipients)
  assert.deepEqual([...summary.counts], [['一等奖', 29], ['二等奖', 1]])
  assert.equal(summary.first, -1)
  assert.equal(awardBatch(plan.recipients, '一等奖', false).overwritten, 1)
  assert.deepEqual(mailSubmission(plan).awards, ['一等奖', '二等奖', ...Array(28).fill('一等奖')])
})

test('按学号匹配乱序表格，保留前导零和大小写，共用邮箱不影响匹配', () => {
  const plan = awards()
  const batch = awardBatch(plan.recipients, '学号\t奖项\r\na2\t铜奖\r\n 001 \t 金奖 \r\nA2\t银奖\r\n', true)
  assert.deepEqual(batch.errors, [])
  batch.apply()
  assert.deepEqual(mailSubmission(plan), { ids: [50, 49, 48], awards: ['金奖', '银奖', '铜奖'] })
})

test('粘贴批次出现未匹配、重复或漏填时标出原行号，不能部分应用', () => {
  const { recipients } = awards()
  recipients[0].detail = '原奖项'
  const batch = awardBatch(recipients, '001\t金奖\n\n1\t银奖\n 001 \t特奖\nA2\t\n\t铜奖\na2\t甲\t乙', true)
  assert.equal(batch.count, 0)
  batch.apply()
  assert.equal(recipients[0].detail, '原奖项')
  const message = batch.errors.join('\n')
  for (const issue of [/第 3 行.*未匹配/, /第 4 行.*第 1 行重复/, /第 5 行.*漏填奖项/, /第 6 行.*漏填学号/, /第 7 行.*两列/]) {
    assert.match(message, issue)
  }
})

test('粘贴部分学号后继续核对漏填和格式，不能提交不完整名单', () => {
  const plan = awards()
  const batch = awardBatch(plan.recipients, 'A2\t金奖', true)
  batch.apply()
  plan.recipients[2].detail = '非法\u200b字符'
  const summary = awardSummary(plan.recipients)
  assert.deepEqual([...summary.counts], [['金奖', 1]])
  assert.equal(summary.missing, 1)
  assert.equal(summary.invalid, 1)
  assert.equal(summary.first, 0)
  assert.equal(mailSubmission(plan), undefined)
  for (const value of ['　', '非法\u200b字符', '奖'.repeat(129)]) {
    assert.ok(awardBatch(plan.recipients, value, false).errors.length)
    assert.ok(awardBatch(plan.recipients, '001\t' + value, true).errors.length)
  }
})
