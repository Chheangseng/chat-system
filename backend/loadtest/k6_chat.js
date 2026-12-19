import http from 'k6/http'
import { check, sleep } from 'k6'

const BASE_URL = __ENV.BASE_URL || 'http://localhost:9999'

export const options = {
  stages: [
    { duration: '10s', target: 20 },
    { duration: '30s', target: 50 },
    { duration: '10s', target: 0 },
  ],
  thresholds: {
    http_req_duration: ['p(95)<150', 'p(99)<400'],
    http_req_failed: ['rate<0.01'],
  },
}

export function setup() {
  const email = `loadtest_${Date.now()}@example.com`
  const username = `lt_${Date.now()}`
  const regRes = http.post(
    `${BASE_URL}/api/v1/auth/register`,
    JSON.stringify({ username, name: 'Load Tester', email, password: 'password123' }),
    { headers: { 'Content-Type': 'application/json' } },
  )
  check(regRes, { 'register 201': r => r.status === 201 })
  const token = regRes.json('data.access_token')
  const headers = { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' }

  const roomRes = http.post(
    `${BASE_URL}/api/v1/rooms/group`,
    JSON.stringify({ name: 'Loadtest Room', visibility: 'public' }),
    { headers },
  )
  check(roomRes, { 'create room 201': r => r.status === 201 })
  return { token, roomId: roomRes.json('data.id') }
}

export default function (data) {
  const headers = { Authorization: `Bearer ${data.token}`, 'Content-Type': 'application/json' }
  const clientMsgId = `k6-${__VU}-${__ITER}`

  const sendRes = http.post(
    `${BASE_URL}/api/v1/rooms/${data.roomId}/messages`,
    JSON.stringify({ content: `hello from VU ${__VU} iter ${__ITER}`, client_msg_id: clientMsgId }),
    { headers },
  )
  check(sendRes, { 'send 201': r => r.status === 201 })

  // Idempotent retry must NOT duplicate
  const retryRes = http.post(
    `${BASE_URL}/api/v1/rooms/${data.roomId}/messages`,
    JSON.stringify({ content: `hello from VU ${__VU} iter ${__ITER}`, client_msg_id: clientMsgId }),
    { headers },
  )
  check(retryRes, {
    'retry returns same id': r => r.status === 201 && r.json('data.id') === sendRes.json('data.id'),
  })

  const listRes = http.get(
    `${BASE_URL}/api/v1/rooms/${data.roomId}/messages?limit=50`,
    { headers },
  )
  check(listRes, { 'list 200': r => r.status === 200 })

  const syncRes = http.get(
    `${BASE_URL}/api/v1/rooms/${data.roomId}/messages/sync?last_seen_seq=0&limit=50`,
    { headers },
  )
  check(syncRes, { 'sync 200': r => r.status === 200 })

  sleep(0.1)
}
