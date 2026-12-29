export function externalIPv4(value) {
  const parts = String(value).split('.')
  if (parts.length !== 4 || !parts.every(p => /^(0|[1-9]\d{0,2})$/.test(p) && Number(p) <= 255)) return false
  const [a, b] = parts.map(Number)
  return a > 0 && a < 224 && ![10, 127].includes(a) &&
    !(a === 100 && b >= 64 && b <= 127) && !(a === 169 && b === 254) &&
    !(a === 172 && b >= 16 && b <= 31) && !(a === 192 && b === 168)
}

export function externalHost(route) {
  return externalIPv4(String(route.cidr).replace(/\/32$/, ''))
}
