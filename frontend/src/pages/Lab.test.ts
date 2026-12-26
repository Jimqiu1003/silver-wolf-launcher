import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, expect, it, vi } from 'vitest'
import Lab from './Lab.svelte'
import { api } from '../lib/api'
import type { LabStatus } from '../lib/api'

vi.mock('../lib/api', () => ({
  api: {
    artwork: vi.fn(),
    labStatus: vi.fn(async () => ({ version:'4.0.0', server:'zizzy', phase:'idle', clientIssue:'缺少入口', ports:null })),
    labAction: vi.fn(async () => '操作完成'),
    labPlayers: vi.fn(async () => [])
  },
  errText: String
}))
afterEach(() => { cleanup(); vi.clearAllMocks() })
it('keeps server controls available without a private client and reads saves on demand',async () => {
  render(Lab,{gameId:'wuwa',title:'鸣潮'})
  await screen.findByText('缺少入口')
  expect((screen.getByText('启动游戏') as HTMLButtonElement).disabled).toBe(true)
  expect(api.labPlayers).not.toHaveBeenCalled()
  await fireEvent.click(screen.getByText('启动服务端'))
  await waitFor(() => expect(api.labAction).toHaveBeenCalledWith('wuwa','start'))
  await fireEvent.click(screen.getByText('读取账号与背包'))
  await screen.findByText('此服务端暂无本地账号')
})

it('displays the verified service independently of the client and clears sidebar on exit', async () => {
  const onStatus = vi.fn(), onMods = vi.fn()
  vi.mocked(api.labStatus).mockResolvedValueOnce({
    version: '4.0.0', server: 'zizzy', phase: 'ready', clientIssue: '缺少入口',
    modIssue: 'WWMI 已安装，尚未指定游戏目录', importer: 'WWMI',
    ports: [{role:'配置', protocol:'TCP', port:5500, pid:7, verified:true, conflict:false}],
  } as LabStatus)
  const view = render(Lab, {gameId:'wuwa', title:'鸣潮', onStatus, onMods})
  await screen.findByText('PID 7')
  expect(onStatus).toHaveBeenCalledWith({game:false,server:true})
  expect(screen.getByText('更换封面')).toBeTruthy()
  expect((screen.getByText('停止服务端') as HTMLButtonElement).disabled).toBe(false)
  await fireEvent.click(screen.getByRole('checkbox'))
  expect((screen.getByText('启动游戏') as HTMLButtonElement).disabled).toBe(true)
  await fireEvent.click(screen.getByText('管理 MOD'))
  expect(onMods).toHaveBeenCalledOnce()
  view.unmount()
  expect(onStatus).toHaveBeenLastCalledWith(null)
})
