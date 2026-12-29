import assert from 'node:assert/strict'
import { randomBytes } from 'node:crypto'

const base = 'http://127.0.0.1:18181'
async function call(path, token, method='GET', body, status=200) {
  const result = await fetch(base + path, {
    method, headers: {'Content-Type':'application/json', Authorization:'Bearer '+token},
    body:JSON.stringify(body),
  })
  assert.equal(result.status,status,path+' returned '+result.status)
  if (status < 300 && status !== 204) return result.json()
}
const {token} = await call('/admin/auth/login','','POST',{
  email:'lab-admin@sdwan.test',password:process.env.LAB_ADMIN_PASSWORD,
})
const invite = await call('/admin/enrollments',token,'POST',{owner:'office-smoke',purpose:'client'},201)
const register = credential => ({
  hostname:'office-smoke',admin_token:credential,public_key:randomBytes(32).toString('base64'),os:'linux',client_version:'v1.2.7',
})
const endpoint='/api/v1/devices/register'
const device=await call(endpoint,'','POST',register(invite.token),201)
const path='/admin/devices/'+device.device_id
try {
  await call(endpoint,'','POST',register(invite.token),401)
  const list=await call('/admin/enrollments',token)
  assert.ok(list.some(x=>x.device_id===device.device_id && x.owner==='office-smoke' && x.registered_name==='office-smoke'))
  await call(path+'/status',token,'POST',{paused:true},204)
  await call('/api/v1/netmap',device.device_token,'GET',undefined,401)
  await call(path+'/status',token,'POST',{paused:false},204)
  await call('/api/v1/netmap',device.device_token)
  const unused=await call('/admin/enrollments',token,'POST',{},201)
  await call('/admin/enrollments/'+unused.enrollment.id,token,'DELETE',undefined,204)
  await call(endpoint,'','POST',register(unused.token),401)
} finally {
  const response=await fetch(base+path,{method:'DELETE',headers:{Authorization:'Bearer '+token}})
  assert.ok(response.ok)
}
console.log('Office enrollment and device lifecycle passed')
