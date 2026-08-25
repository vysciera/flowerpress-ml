import net from 'node:net'

const ports = process.argv.slice(2).map(Number).filter((port) => Number.isInteger(port) && port > 0)
if (!ports.length) process.exit(0)

async function assertFree(port) {
  await new Promise((resolve, reject) => {
    const server = net.createServer()
    server.unref()
    server.once('error', (error) => {
      if (error?.code === 'EADDRINUSE') {
        reject(new Error(`development port ${port} is already in use; stop the stale Flowerpress/Vite process before starting this checkout`))
        return
      }
      reject(error)
    })
    server.listen({ host: '127.0.0.1', port }, () => server.close(resolve))
  })
}

try {
  for (const port of ports) await assertFree(port)
} catch (error) {
  console.error(error.message)
  process.exit(1)
}
