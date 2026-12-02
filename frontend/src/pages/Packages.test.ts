import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('../lib/api', () => ({
  api: { packages: vi.fn() },
  errText: (e: unknown) => (e instanceof Error ? e.message : String(e)),
}))

import Packages from './Packages.svelte'
import { api } from '../lib/api'

const packagesFn = api.packages as unknown as ReturnType<typeof vi.fn>

afterEach(cleanup)

beforeEach(() => {
  packagesFn.mockReset()
})

function pkg(over: Record<string, unknown> = {}) {
  return {
    key: 'k',
    name: 'K',
    verdict: 'current',
    message: '',
    prompt: false,
    latest: '',
    deployed: '',
    skipped: '',
    ...over,
  }
}

const OK_VIEW = {
  state: 'ok',
  value: [
    pkg({
      key: 'srmi',
      name: 'SRMI',
      verdict: 'current',
      message: '已是最新（2.4.3）',
      latest: '2.4.3',
      deployed: '2.4.3',
    }),
    pkg({
      key: 'gimi',
      name: 'GIMI',
      verdict: 'update-available',
      message: '可更新：8.9.3 → 8.9.4',
      prompt: true,
      latest: '8.9.4',
      deployed: '8.9.3',
    }),
    pkg({
      key: 'zzmi',
      name: 'ZZMI',
      verdict: 'skipped',
      message: '上游 1.5.2 已发布，但你已跳过该版本（当前 1.5.1）',
      latest: '1.5.2',
      deployed: '1.5.1',
      skipped: '1.5.2',
    }),
    pkg({ key: 'wwmi', name: 'WWMI', verdict: 'not-installed', message: '未安装，上游最新为 1.0.0', latest: '1.0.0' }),
  ],
  message: '',
}

const errorState = { state: 'error' as const, value: [], message: '读取配置失败: 配置文件不是合法 JSON' }

describe('ok：每行显示可读文案', () => {
  it('verdict 翻译成中文，五个枚举都有说法', async () => {
    packagesFn.mockResolvedValue(OK_VIEW)
    render(Packages)

    await waitFor(() => expect(screen.getByText('SRMI')).toBeTruthy())
    expect(screen.getByText('已是最新')).toBeTruthy()
    expect(screen.getByText('可更新')).toBeTruthy()
    expect(screen.getByText('你主动跳过了该版本')).toBeTruthy()
    expect(screen.getByText('未安装')).toBeTruthy()

    // 不能把英文枚举直接甩给用户
    expect(screen.queryByText('update-available')).toBeNull()
    expect(screen.queryByText('not-installed')).toBeNull()
  })

  it('显示 latest / deployed / skipped', async () => {
    packagesFn.mockResolvedValue(OK_VIEW)
    render(Packages)

    await waitFor(() => expect(screen.getByText('SRMI')).toBeTruthy())
    expect(screen.getByText('8.9.4')).toBeTruthy()
    expect(screen.getByText('8.9.3')).toBeTruthy()
    expect(screen.getByText('1.5.1')).toBeTruthy()
    // ZZMI 的 latest 与 skipped 是同一个版本号，会出现两次
    expect(screen.getAllByText('1.5.2').length).toBe(2)
  })

  it('有跳过记录时才显示「已跳过」栏', async () => {
    packagesFn.mockResolvedValue(OK_VIEW)
    const { container } = render(Packages)

    await waitFor(() => expect(screen.getByText('SRMI')).toBeTruthy())
    // 表头只出现一次，不是每行重复
    expect(screen.getAllByText('已跳过').length).toBe(1)
    expect(container.querySelectorAll('[data-verdict="skipped"]').length).toBe(1)
  })

  it('没有任何跳过记录时整栏不出现', async () => {
    packagesFn.mockResolvedValue({
      state: 'ok',
      value: [pkg({ key: 'srmi', name: 'SRMI', verdict: 'current', latest: '2.4.3', deployed: '2.4.3' })],
      message: '',
    })
    render(Packages)

    await waitFor(() => expect(screen.getByText('SRMI')).toBeTruthy())
    expect(screen.queryByText('已跳过')).toBeNull()
  })
})

describe('skipped 是用户的选择，不是错误', () => {
  it('明确说明是自己跳过的，并给出不会反复提示的预期', async () => {
    packagesFn.mockResolvedValue(OK_VIEW)
    render(Packages)

    await waitFor(() => expect(screen.getByText('你主动跳过了该版本')).toBeTruthy())
    expect(screen.getByText(/这个版本不会再提示/)).toBeTruthy()
    // 后端原话里也有"你已跳过"
    expect(screen.getByText(/你已跳过该版本/)).toBeTruthy()
    // 不能被渲染成"待处理/出错"
    expect(screen.queryByText('出错了')).toBeNull()
    expect(screen.queryByText('读取包状态失败')).toBeNull()
  })

  it('skipped 行不使用错误态配色（中性灰）', async () => {
    packagesFn.mockResolvedValue(OK_VIEW)
    const { container } = render(Packages)

    await waitFor(() => expect(screen.getByText('ZZMI')).toBeTruthy())
    const row = container.querySelector('[data-verdict="skipped"]') as HTMLElement
    const verdict = row.querySelector('.verdict') as HTMLElement
    expect(verdict.getAttribute('data-tone')).toBe('muted')
  })
})

describe('prompt 视觉强调', () => {
  it('prompt: true 的行带强调标记与「建议更新」', async () => {
    packagesFn.mockResolvedValue(OK_VIEW)
    const { container } = render(Packages)

    await waitFor(() => expect(screen.getByText('GIMI')).toBeTruthy())
    const boosted = container.querySelector('[data-prompt="true"]') as HTMLElement
    expect(boosted).toBeTruthy()
    expect(boosted.textContent).toContain('建议更新')

    // 其它行不强调
    const others = container.querySelectorAll('[data-prompt="false"]')
    expect(others.length).toBe(OK_VIEW.value.length - 1)
  })
})

describe('四态：读不到不等于没有', () => {
  it('unavailable 显示不可用与下一步，不渲染空列表', async () => {
    packagesFn.mockResolvedValue({
      state: 'unavailable',
      value: [],
      message: '没有可展示的组件；请先在「设置」中指定 XXMI 或 SRMI 位置',
    })
    render(Packages)

    await waitFor(() => expect(screen.getByText('包信息当前不可用')).toBeTruthy())
    expect(screen.getByText(/请先在「设置」中指定/)).toBeTruthy()
    expect(screen.queryByText('没有可展示的包')).toBeNull()
  })

  it('error 显示原因原文', async () => {
    packagesFn.mockResolvedValue(errorState)
    render(Packages)

    await waitFor(() => expect(screen.getByText('读取包状态失败')).toBeTruthy())
    expect(screen.getByText(/配置文件不是合法 JSON/)).toBeTruthy()
  })

  it('ok 但空数组时说的是「没有可展示的包」', async () => {
    packagesFn.mockResolvedValue({ state: 'ok', value: [], message: '' })
    render(Packages)

    await waitFor(() => expect(screen.getByText('没有可展示的包')).toBeTruthy())
  })

  it('刷新按钮重新读取', async () => {
    packagesFn.mockResolvedValue(OK_VIEW)
    render(Packages)

    await waitFor(() => expect(screen.getByText('SRMI')).toBeTruthy())
    await fireEvent.click(screen.getByRole('button', { name: '刷新' }))
    await waitFor(() => expect(packagesFn).toHaveBeenCalledTimes(2))
  })
})
