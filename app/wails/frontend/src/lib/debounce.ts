// debounce runs fn once calls stop for `wait` ms. flush runs a pending call
// now; cancel drops it.
export function debounce<A extends unknown[]>(fn: (...args: A) => void, wait: number) {
  let timer: ReturnType<typeof setTimeout> | undefined
  let last: A | undefined
  const run = () => {
    timer = undefined
    const args = last!
    last = undefined
    fn(...args)
  }
  const call = (...args: A) => {
    last = args
    if (timer !== undefined) clearTimeout(timer)
    timer = setTimeout(run, wait)
  }
  call.flush = () => {
    if (timer !== undefined) {
      clearTimeout(timer)
      run()
    }
  }
  call.cancel = () => {
    if (timer !== undefined) clearTimeout(timer)
    timer = undefined
    last = undefined
  }
  call.pending = () => timer !== undefined
  return call
}
