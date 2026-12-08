import { describe, expect, it } from 'vitest'
import {
  bodySnippet, buttonLabel, checkoutCode, contrastText, checkoutElement, cspDirectives, elementJsx, escapeHtml, headerCode, headerSnippet,
  isHexColor, MAX_PRICING_PLANS, pricingTableCode, pricingTableElement, safeColor,
} from '../embedSnippets'

describe('escapeHtml', () => {
  it('escapes markup and both quote kinds', () => {
    expect(escapeHtml(`<a href="x">'&'</a>`)).toBe('&lt;a href=&quot;x&quot;&gt;&#39;&amp;&#39;&lt;/a&gt;')
  })
})

describe('headerCode', () => {
  it('points at paylanggan.js on the dashboard origin with the site and API', () => {
    expect(headerCode('https://app.example', 'pl_site_abc', 'https://api.example')).toBe(`<script
  src="https://app.example/paylanggan.js"
  data-pl-site="pl_site_abc"
  data-pl-api-url="https://api.example">
</script>`)
  })
})

describe('checkoutCode', () => {
  it('keeps the old plain button when no style is chosen', () => {
    expect(checkoutCode({ planPublicId: 'pl_plan_1', planName: 'Pro' })).toBe(`<button
  data-pl-checkout
  data-pl-plan="pl_plan_1">
  Langganan Pro
</button>`)
  })

  it('escapes add-ons, coupon and plan name', () => {
    const code = checkoutCode({ planPublicId: 'pl_plan_1', planName: 'A <b>', addOns: [{ add_on_id: 'x', quantity: 2 }], coupon: ' HEMAT" ' })
    expect(code).toContain('data-pl-add-ons="[{&quot;add_on_id&quot;:&quot;x&quot;,&quot;quantity&quot;:2}]"')
    expect(code).toContain('data-pl-coupon="HEMAT&quot;"')
    expect(code).toContain('Langganan A &lt;b&gt;')
  })

  it('adds style and a validated color for solid and outline', () => {
    const solid = checkoutCode({ planPublicId: 'p', planName: 'Pro', style: { variant: 'solid', color: '#ABCDEF', label: 'Mulai sekarang' } })
    expect(solid).toContain('data-pl-style="solid"')
    expect(solid).toContain('data-pl-color="#abcdef"')
    expect(solid).toContain('Mulai sekarang')
    const outline = checkoutCode({ planPublicId: 'p', planName: 'Pro', style: { variant: 'outline', color: 'red;x', label: '' } })
    expect(outline).toContain('data-pl-style="outline"')
    expect(outline).toContain('data-pl-color="#3155f5"')
    expect(outline).toContain('Langganan Pro')
  })

  it('leaves style attributes out for polos', () => {
    const code = checkoutCode({ planPublicId: 'p', planName: 'Pro', style: { variant: 'polos', color: '#000000', label: 'Beli' } })
    expect(code).not.toContain('data-pl-style')
    expect(code).not.toContain('data-pl-color')
    expect(code).toContain('Beli')
  })
})

describe('colors and labels', () => {
  it('accepts only #rgb and #rrggbb', () => {
    expect(isHexColor('#fff')).toBe(true)
    expect(isHexColor('#12ab9F')).toBe(true)
    expect(isHexColor('#12ab9')).toBe(false)
    expect(isHexColor('blue')).toBe(false)
    expect(isHexColor('#fff;background:url(x)')).toBe(false)
    expect(safeColor('nope', '#000000')).toBe('#000000')
  })

  it('falls back to the default label and trims long ones', () => {
    expect(buttonLabel({ variant: 'solid', color: '#000', label: '   ' }, 'Pro')).toBe('Langganan Pro')
    expect(buttonLabel({ variant: 'solid', color: '#000', label: 'x'.repeat(80) }, 'Pro')).toHaveLength(60)
  })
})

describe('pricingTableCode', () => {
  it('lists plans, the highlight and the color on one div', () => {
    expect(pricingTableCode(['a', 'b', 'c'], { highlight: 'b', color: '#0F766E' }))
      .toBe('<div data-pl-pricing data-pl-plans="a,b,c" data-pl-highlight="b" data-pl-color="#0f766e"></div>')
  })

  it(`keeps at most ${MAX_PRICING_PLANS} unique plans`, () => {
    const element = pricingTableElement(['1', '2', '2', '3', '4', '5', '6', '7'])
    expect(element.attrs.find(([name]) => name === 'data-pl-plans')?.[1]).toBe('1,2,3,4,5,6')
  })

  it('drops a highlight that is not in the table', () => {
    expect(pricingTableCode(['a'], { highlight: 'z' })).not.toContain('data-pl-highlight')
  })
})

describe('platform snippets', () => {
  const header = headerCode('https://app.example', 'pl_site_abc', 'https://api.example')

  it('keeps the HTML header as is and explains where React and WordPress put it', () => {
    expect(headerSnippet('html', header).code).toBe(header)
    expect(headerSnippet('react', header).code).toContain('index.html')
    expect(headerSnippet('react', header).code).toContain(header)
    expect(headerSnippet('wordpress', header).note).toContain('header')
  })

  it('writes the checkout button as JSX with string-safe values', () => {
    const element = checkoutElement({ planPublicId: 'pl_plan_1', planName: 'Pro {x}', addOns: [{ add_on_id: 'a', quantity: 1 }] })
    const jsx = bodySnippet('react', element)
    expect(jsx.language).toBe('JSX')
    expect(jsx.code).toContain('type="button"')
    expect(jsx.code).toContain('data-pl-checkout=""')
    expect(jsx.code).toContain('data-pl-add-ons={"[{\\"add_on_id\\":\\"a\\",\\"quantity\\":1}]"}')
    expect(jsx.code).toContain('{"Langganan Pro {x}"}')
  })

  it('writes the pricing table as a self-closing JSX div', () => {
    expect(elementJsx(pricingTableElement(['a', 'b'], { color: '#111111' })))
      .toBe('<div data-pl-pricing="" data-pl-plans="a,b" data-pl-color="#111111" />')
  })

  it('uses the HTML code inside a WordPress custom HTML block', () => {
    const element = pricingTableElement(['a'])
    expect(bodySnippet('wordpress', element).code).toBe(bodySnippet('html', element).code)
    expect(bodySnippet('wordpress', element).note).toContain('HTML Khusus')
  })
})

describe('cspDirectives', () => {
  it('allows the script and frame from the checkout origin and requests to the API origin', () => {
    expect(cspDirectives('https://app.example', 'https://api.example/v1/')).toBe(
      'script-src https://app.example;\nframe-src https://app.example;\nconnect-src https://api.example;',
    )
  })
})

describe('contrastText', () => {
  it('puts white text on dark colors and dark text on light ones', () => {
    expect(contrastText('#3155f5')).toBe('#ffffff')
    expect(contrastText('#111')).toBe('#ffffff')
    expect(contrastText('#facc15')).toBe('#111827')
    expect(contrastText('#ffffff')).toBe('#111827')
  })
})
