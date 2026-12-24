// The only part of Node.js that the tests need.
declare module 'node:child_process' {
  export function execFile(file: string, args: string[], options: { cwd: string }, done: (error: Error | null) => void): void
}
