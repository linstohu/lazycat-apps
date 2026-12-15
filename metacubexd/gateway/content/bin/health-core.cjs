const http = require('node:http');

const socketPath = process.env.NITRO_UNIX_SOCKET;
if (!socketPath) {
  console.error('NITRO_UNIX_SOCKET is not set');
  process.exit(1);
}

const request = http.get({
  socketPath,
  path: '/api/control/health',
  timeout: 3000,
}, (response) => {
  response.resume();
  if (response.statusCode !== 200) {
    console.error(`Control health check returned HTTP ${response.statusCode}`);
    process.exitCode = 1;
  }
});

request.on('timeout', () => request.destroy(new Error('Control health check timed out')));
request.on('error', (error) => {
  console.error(error.message);
  process.exitCode = 1;
});
