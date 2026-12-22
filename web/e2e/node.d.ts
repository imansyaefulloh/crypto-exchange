// The only part of Node.js that the tests need.
declare module 'node:child_process' {
  export function execFileSync(command: string, args: string[], options: { cwd: string }): unknown
}
