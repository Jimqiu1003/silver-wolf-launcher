import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

// 素材组件的四条硬要求都在这里钉住：
// 四态、破图兜底、默认图才出现的替换入口、后端未就绪时不崩。

vi.mock('../lib/api', () => ({
  api: { setArtwork: vi.fn(), resetArtwork: vi.fn() },
  errText: (e: unknown) => (e instanceof Error ? e.message : String(e)),
}))

import Artwork from './Artwork.svelte'
import { api } from '../lib/api'

const setArtwork = api.setArtwork as unknown as ReturnType<typeof vi.fn>
const resetArtwork = api.resetArtwork as unknown as ReturnType<typeof vi.fn>

afterEach(cleanup)

beforeEach(() => {
  setArtwork.mockReset()
  resetArtwork.mockReset()
})

const IMAGE = { URI: 'http://127.0.0.1/artwork/hsr-hero.webp', Width: 1600, Height: 600, IsDefault: true }

function renderArt(over: Record<string, unknown> = {}) {
  return render(Artwork, {
    props: {
      field: { state: 'ok', value: IMAGE },
      name: '崩坏：星穹铁道',
      kind: 'hero',
      gameId: 'hsr',
      ...over,
    },
  })
}

describe('四态', () => {
  it('ok 且有 URI 时渲染图片', () => {
    const { container } = renderArt()
    const img = container.querySelector('img')
    expect(img).toBeTruthy()
    expect(img!.getAttribute('src')).toBe(IMAGE.URI)
    // 图是装饰性背景，不给读屏重复朗读一遍
    expect(img!.getAttribute('alt')).toBe('')
  })

  it('unavailable 时不渲染 img，回落色块 + 首字 + 原因', () => {
    const { container } = renderArt({
      field: { state: 'unavailable', value: { URI: '', Width: 0, Height: 0, IsDefault: false }, message: '素材服务尚未就绪' },
    })
    expect(container.querySelector('img')).toBeNull()
    expect(screen.getByText('崩')).toBeTruthy()
    expect(screen.getByText('素材服务尚未就绪')).toBeTruthy()
  })

  it('error 时显示后端原文', () => {
    renderArt({
      field: { state: 'error', value: { URI: '', Width: 0, Height: 0, IsDefault: false }, message: '生成失败：模板缺失' },
    })
    expect(screen.getByText('生成失败：模板缺失')).toBeTruthy()
  })

  it('unknown 也不空白', () => {
    const { container } = renderArt({
      field: { state: 'unknown', value: { URI: '', Width: 0, Height: 0, IsDefault: false } },
    })
    expect(container.querySelector('img')).toBeNull()
    expect(screen.getByRole('img')).toBeTruthy()
  })

  it('ok 但 URI 为空时同样回落色块（不渲染裂图）', () => {
    const { container } = renderArt({
      field: { state: 'ok', value: { URI: '', Width: 0, Height: 0, IsDefault: true } },
    })
    expect(container.querySelector('img')).toBeNull()
    expect(screen.getByRole('img')).toBeTruthy()
  })
})

describe('破图兜底', () => {
  it('img 触发 error 后回落到色块 + 首字', async () => {
    const { container } = renderArt()
    const img = container.querySelector('img')!
    await fireEvent.error(img)

    expect(container.querySelector('img')).toBeNull()
    expect(screen.getByText('崩')).toBeTruthy()
    expect(screen.getByText(/图片无法加载/)).toBeTruthy()
  })

  it('换成新的 URI 后重新尝试渲染（不会永远停在兜底）', async () => {
    const { container, component } = renderArt()
    await fireEvent.error(container.querySelector('img')!)
    expect(container.querySelector('img')).toBeNull()

    await component.$set({
      field: {
        state: 'ok',
        value: { ...IMAGE, URI: 'http://127.0.0.1/artwork/other.webp' },
      },
    })
    expect(container.querySelector('img')).toBeTruthy()
  })
})

describe('替换入口', () => {
  it('默认图 + 可编辑时给出文本框与应用按钮', () => {
    renderArt({ editable: true })
    expect(screen.getByLabelText('图片路径')).toBeTruthy()
    expect(screen.getByRole('button', { name: '应用' })).toBeTruthy()
  })

  it('不可编辑时没有设置区（Hero 背景用）', () => {
    renderArt()
    expect(screen.queryByLabelText('图片路径')).toBeNull()
  })

  it('填路径点应用会调用 setArtwork，并把结果文案显示出来', async () => {
    setArtwork.mockResolvedValue('已替换，源文件可删除')
    renderArt({ editable: true })

    const input = screen.getByLabelText('图片路径') as HTMLInputElement
    await fireEvent.input(input, { target: { value: 'C:\\Pictures\\hero.png' } })
    await fireEvent.click(screen.getByRole('button', { name: '应用' }))

    expect(setArtwork).toHaveBeenCalledWith('hsr', 'hero', 'C:\\Pictures\\hero.png')
    expect(await screen.findByText('已替换，源文件可删除')).toBeTruthy()
  })

  it('绑定缺失时给出可读提示而不是抛错', async () => {
    delete (api as { setArtwork?: unknown }).setArtwork
    renderArt({ editable: true })

    await fireEvent.input(screen.getByLabelText('图片路径'), { target: { value: 'x.png' } })
    await fireEvent.click(screen.getByRole('button', { name: '应用' }))

    expect(await screen.findByText(/素材服务尚未就绪/)).toBeTruthy()
    ;(api as Record<string, unknown>).setArtwork = setArtwork
  })

  it('自定义图（IsDefault=false）时提供恢复默认，调用 resetArtwork', async () => {
    resetArtwork.mockResolvedValue('已恢复默认图')
    renderArt({
      editable: true,
      field: { state: 'ok', value: { ...IMAGE, IsDefault: false } },
    })

    await fireEvent.click(screen.getByRole('button', { name: '恢复默认' }))
    expect(resetArtwork).toHaveBeenCalledWith('hsr', 'hero')
    expect(await screen.findByText('已恢复默认图')).toBeTruthy()
  })

  it('默认图状态下不显示恢复默认（没有可恢复的东西）', () => {
    renderArt({ editable: true })
    expect(screen.queryByRole('button', { name: '恢复默认' })).toBeNull()
  })
})
