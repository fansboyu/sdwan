import test from 'node:test'
import assert from 'node:assert/strict'
import { recent, enrollmentState } from './office.js'

test('future, missing and stale reports do not prove availability', () => {
  const now = Date.now()
  for (const value of [null,'bad',new Date(now+1000),new Date(now-61000)]) assert.equal(recent(value,now),false)
  assert.equal(recent(new Date(now-1000),now),true)
})
test('terminal states take precedence over expiry', () => {
  assert.equal(enrollmentState({used_at:1},0),'已使用')
  assert.equal(enrollmentState({revoked_at:1},0),'已撤销')
  assert.equal(enrollmentState({expires_at:'2020-01-01'},Date.now()),'已过期')
})
