<script setup lang="ts">
import { computed } from 'vue'
import { canMail, canManageEntry, mailActions, mailStatuses, type MailAction, type MailState } from './mail'
import { credentialState, credentialStates, dateText, eligible, operations, profileColumns, statuses, type Participant, type Profile, type Operation } from './roster'

const props = defineProps<{ rows: Participant[] | Profile[]; busy?: boolean; mail?: MailState }>()
const { name, studentId, email } = profileColumns
const columns = computed(() => props.mail ? { name, studentId, email } : profileColumns)
const detailLabel = computed(() => props.mail?.kind === 'promotion' ? '下一场赛事' : props.mail?.kind === 'award' ? '奖项' : '')
const showDelivery = computed(() => props.mail?.enabled || roster.value.some(item => item.delivery?.jobId))
const roster = computed(() => props.rows.map(row => ({
  row, identity: row.studentId || row.email, delivery: 'id' in row ? props.mail?.rows.get(row.id) : undefined,
})))
const selected = defineModel<Set<number>>()
const all = defineModel<boolean>('all')
defineEmits<{
  edit: [person: Participant]; operate: [mode: Operation, person: Participant]; mail: [mode: MailAction, person: Participant]
  entry: [mode: 'edit' | 'remove', person: Participant]
}>()
</script>

<template>
  <table class="roster" :aria-label="mail ? '邮件投递记录' : selected ? '选手名单' : '选手导入预览'">
    <thead>
      <tr>
        <th v-if="selected" class="row-select" scope="col" aria-label="选择">
          <label v-if="!mail">
            <input v-model="all" type="checkbox" aria-label="全选当前筛选结果" :disabled="busy" :indeterminate="!!selected.size && !all" />
            <span>全选当前结果</span>
          </label>
        </th>
        <th v-for="(label, key) in columns" :key="key" scope="col">{{ label }}</th>
        <template v-if="selected">
          <th v-if="!mail" scope="col">账号密码</th>
          <th scope="col">{{ detailLabel || '兑换码状态' }}</th>
          <th v-if="!mail" scope="col">领取时间</th>
          <template v-else-if="showDelivery"><th scope="col">投递状态</th><th scope="col">更新时间</th></template>
          <th scope="col">操作</th>
        </template>
      </tr>
    </thead>
    <tbody>
      <tr v-for="{ row, identity, delivery } in roster" :key="'id' in row ? row.id : row.studentId"
        :tabindex="selected ? undefined : 0">
        <td v-if="selected && 'id' in row" class="row-select">
          <input v-model="selected" type="checkbox" :aria-label="'选择 ' + identity" :value="row.id" :disabled="busy" />
        </td>
        <td v-for="(label, key) in columns" :key="key" class="profile-cell" :data-label="label"
          :title="row[key] || undefined" tabindex="-1">{{ row[key] || '—' }}</td>
        <template v-if="selected && 'id' in row">
          <td v-if="!mail" data-label="账号密码"><span class="badge" :class="credentialState(row)">{{ credentialStates[credentialState(row)] }}</span></td>
          <td v-if="detailLabel" :data-label="detailLabel" class="entry-detail">
            {{ delivery?.detail }}
            <small v-if="delivery?.sentDetail" class="muted">上次发送 · {{ delivery.sentDetail }}</small>
          </td>
          <td v-else data-label="兑换码状态"><span class="badge" :class="row.status">{{ statuses[row.status] }}</span></td>
          <template v-if="mail">
            <td v-if="showDelivery" data-label="投递状态">
              <span v-if="delivery" class="badge" :class="delivery.status">{{ mailStatuses[delivery.status] }}</span>
              <span v-else>—</span>
            </td>
            <td v-if="showDelivery" data-label="更新时间">{{ delivery?.updatedAt ? dateText(delivery.updatedAt) : '—' }}</td>
            <td class="row-actions">
              <button v-if="canManageEntry(mail, row, 'edit')" class="ghost" :disabled="busy"
                :aria-label="'编辑' + detailLabel + ' ' + identity" @click="$emit('entry', 'edit', row)">
                {{ mail.kind === 'award' ? '编辑奖项' : '编辑赛事名' }}
              </button>
              <template v-for="(label, mode) in mailActions" :key="mode">
                <button v-if="canMail(mail, row, mode)" class="ghost" :disabled="busy"
                  :aria-label="label + ' ' + identity" @click="$emit('mail', mode, row)">{{ label }}</button>
              </template>
              <button v-if="canManageEntry(mail, row, 'remove')" class="ghost danger" :disabled="busy"
                :aria-label="'移出名单 ' + identity" @click="$emit('entry', 'remove', row)">移出</button>
            </td>
          </template>
          <template v-else>
            <td data-label="领取时间">{{ row.claimedAt ? dateText(row.claimedAt) : '—' }}</td>
            <td class="row-actions">
              <button class="ghost" :disabled="busy" :aria-label="'编辑 ' + identity" @click="$emit('edit', row)">编辑</button>
              <button v-if="eligible(row, 'student-id')" class="ghost" :disabled="busy"
                :aria-label="'补录学号 ' + row.email" @click="$emit('operate', 'student-id', row)">补录学号</button>
              <template v-for="(label, mode) in operations" :key="mode">
                <button v-if="eligible(row, mode)" class="ghost" :class="{ danger: mode === 'delete' }" :disabled="busy"
                  :aria-label="label + ' ' + identity" @click="$emit('operate', mode, row)">{{ mode === 'generate' ? '生成' : label }}</button>
              </template>
            </td>
          </template>
        </template>
      </tr>
    </tbody>
  </table>
</template>
