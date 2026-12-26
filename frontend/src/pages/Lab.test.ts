import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, expect, it, vi } from 'vitest'
import Lab from './Lab.svelte'
import { api } from '../lib/api'

vi.mock('../lib/api', () => ({
  api: {
    labStatus: vi.fn(async () => ({ version:'4.0.0', server:'zizzy', phase:'idle', clientIssue:'缺少入口', ports:null })),
    labAction: vi.fn(async () => '操作完成'),
    labPlayers: vi.fn(async () => [])
  },
  errText: String
}))
afterEach(cleanup)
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
