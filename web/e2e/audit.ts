import type { Page } from '@playwright/test'

/**
 * Looks for common barriers on the current page and describes each of them.
 * This can't replace a person with a screen reader, but it never gets tired.
 */
export function findBarriers(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const found = new Set<string>()
    const all = [...document.querySelectorAll<HTMLElement>('body *')]
    // Whatever is inside an image is hidden from screen readers.
    const visible = all.filter((e) => e.checkVisibility({ visibilityProperty: true }) && !e.closest('[role=img] *'))
    const describe = (e: Element) => `<${e.tagName.toLowerCase()}> "${(e.textContent || '').trim().slice(0, 40)}"`

    // Structure: people with a screen reader jump between these.
    if (!document.documentElement.lang) found.add('the page has no language')
    const count = (selector: string) => visible.filter((e) => e.matches(selector)).length
    if (count('main') !== 1) found.add(`${String(count('main'))} main areas instead of one`)
    if (count('h1') !== 1) found.add(`${String(count('h1'))} main headings instead of one`)
    let level = 0
    for (const heading of visible.filter((e) => e.matches('h1, h2, h3, h4'))) {
      const next = Number(heading.tagName[1])
      if (next > level + 1) found.add(`a heading level is missing before ${describe(heading)}`)
      level = next
    }
    const navs = visible.filter((e) => e.matches('nav'))
    if (navs.length > 1 && new Set(navs.map((e) => e.ariaLabel)).size < navs.length) found.add('two menus have the same name')
    for (const table of visible.filter((e) => e.matches('table'))) {
      if (!table.querySelector('th')) found.add(`a table without headers: ${describe(table)}`)
    }

    // Names: a control without one is only "button" or "edit text".
    const named = (e: HTMLElement) =>
      e.ariaLabel?.trim() ||
      e.getAttribute('aria-labelledby') ||
      (e as HTMLInputElement).labels?.length ||
      (!e.matches('input, select, textarea') && e.innerText.trim())
    for (const e of visible.filter((e) => e.matches('a, button, input, select, textarea, summary, [role=button]'))) {
      if (!named(e)) found.add(`a control without a name: ${e.outerHTML.slice(0, 120)}`)
      const { width, height } = e.getBoundingClientRect()
      if (e.matches('button, select, summary') && (width < 24 || height < 24)) {
        found.add(`smaller than 24 pixels: ${describe(e)} is ${width.toFixed()}×${height.toFixed()}`)
      }
    }
    const ids = all.map((e) => e.id).filter(Boolean)
    for (const id of ids) if (ids.indexOf(id) !== ids.lastIndexOf(id)) found.add(`two elements have the id ${id}`)
    for (const attribute of ['aria-labelledby', 'aria-describedby', 'for']) {
      for (const e of all.filter((e) => e.hasAttribute(attribute))) {
        for (const id of e.getAttribute(attribute)?.split(' ') ?? []) {
          if (!document.getElementById(id)) found.add(`${attribute} points at nothing: ${describe(e)}`)
        }
      }
    }

    // Contrast. A canvas turns every way of writing a color into plain numbers.
    const pixel = new OffscreenCanvas(1, 1).getContext('2d', { willReadFrequently: true })
    if (!pixel) throw new Error('no canvas')
    const mix = (colors: string[]) => {
      pixel.clearRect(0, 0, 1, 1)
      for (const color of colors) {
        pixel.fillStyle = color
        pixel.fillRect(0, 0, 1, 1)
      }
      return [...pixel.getImageData(0, 0, 1, 1).data]
    }
    const brightness = (rgb: number[]) =>
      [0.2126, 0.7152, 0.0722].reduce((sum, weight, i) => {
        const c = (rgb[i] ?? 0) / 255
        return sum + weight * (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4)
      }, 0)
    for (const e of visible) {
      const hasText = [...e.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && n.textContent?.trim())
      if (!hasText || e.closest(':disabled, .sr-only')) continue
      const backgrounds = []
      for (let p: Element | null = e; p; p = p.parentElement) backgrounds.unshift(getComputedStyle(p).backgroundColor)
      const style = getComputedStyle(e)
      const [a, b] = [brightness(mix([...backgrounds, style.color])), brightness(mix(backgrounds))]
      const contrast = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)
      const size = parseFloat(style.fontSize)
      const large = size >= 24 || (size >= 18.66 && Number(style.fontWeight) >= 700)
      if (contrast < (large ? 3 : 4.5)) found.add(`contrast of only ${contrast.toFixed(1)}: ${describe(e)}`)
    }

    // Reading must not need scrolling in two directions.
    const { scrollWidth, clientWidth } = document.documentElement
    if (scrollWidth > clientWidth) {
      const wide = visible.filter((e) => e.getBoundingClientRect().right > clientWidth + 1).slice(0, 3)
      found.add(`the page is ${String(scrollWidth)} pixels wide on a screen of ${String(clientWidth)}: ${wide.map(describe).join(', ')}`)
    }
    return [...found]
  })
}
