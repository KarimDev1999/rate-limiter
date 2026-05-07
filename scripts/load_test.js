import http from 'k6/http';
import { check, sleep } from 'k6';

export const options = {
  stages: [
    { duration: '10s', target: 100 },
    { duration: '30s', target: 100 },
    { duration: '10s', target: 500 },
    { duration: '30s', target: 500 },
    { duration: '10s', target: 1000 },
    { duration: '30s', target: 1000 },
    { duration: '10s', target: 0 },
  ],
  thresholds: {
    http_req_duration: ['p(95)<5', 'p(99)<10'],
    http_req_failed: ['rate<0.01'],
  },
};

let counter = 0;

export default function () {
  counter++;
  const payload = JSON.stringify({
    key: 'user:' + (counter % 1000),
    rule: 'default',
  });

  const res = http.post('http://localhost:8081/check', payload, {
    headers: { 'Content-Type': 'application/json' },
  });

  check(res, {
    'status is 200': (r) => r.status === 200,
    'response has allowed': (r) => r.json('allowed') !== undefined,
  });
}
