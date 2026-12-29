import { cleanup,fireEvent,render,screen,waitFor } from '@testing-library/svelte'
import { afterEach,expect,it,vi } from 'vitest'
import ServerConsole from './ServerConsole.svelte'

afterEach(()=>{cleanup();vi.useRealTimers()})
it('服务端日志筛选仅作用于显示，暂停后不轮询，继续后立即获取新内容',async()=>{
  const read=vi.fn().mockResolvedValueOnce('LOGIN ready\n加载资源').mockResolvedValue('更新完成')
  render(ServerConsole,{read})
  const out=await screen.findByLabelText('日志内容') as HTMLTextAreaElement
  await waitFor(()=>expect(out.value).toContain('加载资源'))
  await fireEvent.input(screen.getByLabelText('筛选日志'),{target:{value:'login'}})
  expect(out.value).toBe('LOGIN ready')
  await fireEvent.click(screen.getByText('暂停刷新'))
  expect(read).toHaveBeenCalledTimes(1)
  await fireEvent.click(screen.getByText('继续刷新'))
  await screen.findByDisplayValue('没有匹配的日志')
  await fireEvent.input(screen.getByLabelText('筛选日志'),{target:{value:''}})
  expect(out.value).toBe('更新完成')
  expect(read).toHaveBeenCalledTimes(2)
})
it('慢请求不重入，销毁后停止轮询', async()=>{
  vi.useFakeTimers()
  const read=vi.fn(()=>new Promise<string>(()=>{}))
  const page=render(ServerConsole,{read})
  await vi.advanceTimersByTimeAsync(9000)
  expect(read).toHaveBeenCalledTimes(1)
  page.unmount()
  expect(vi.getTimerCount()).toBe(0)
})
it('读取异常提供错误反馈，手动刷新可以恢复',async()=>{
  const read=vi.fn().mockRejectedValueOnce(new Error('无法读取日志')).mockResolvedValue('已恢复')
  render(ServerConsole,{read})
  expect((await screen.findByRole('alert')).textContent).toContain('无法读取日志')
  await fireEvent.click(screen.getByText('刷新日志'))
  await screen.findByDisplayValue('已恢复')
})
