export function recent(value, now) {
  const age = now - Date.parse(value)
  return age >= 0 && age < 60000
}

export function enrollmentState(item, now) {
  if (item.used_at) return '已使用'
  if (item.revoked_at) return '已撤销'
  return Date.parse(item.expires_at) > now ? '可使用' : '已过期'
}
