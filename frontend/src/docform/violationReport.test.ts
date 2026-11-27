import {describe, expect, it} from 'vitest'
import type {Violation} from '@/api/gen/common'
import {translate} from '@/i18n'
import {focusViolation, locateViolations, sortViolations, useViolationReport, violationMessage, type ViolationCaptions} from './violationReport'

const tr = (key: string, params?: Record<string, string | number>): string => translate('en_US', key, params)
const v = (field: string, message: string): Violation => ({field, key: 'test.unknown', params: {}, message})
const captions: ViolationCaptions = {
  header: {date_time: 'account_movement.field.date_time', account_id: 'account_movement.field.account'},
  line: {account_id: 'account_movement.grid.account', amount: 'doc.violations.amount'},
}

describe('locateViolations', () => {
  it('maps lines by the sent index to the visible line number; missing lines and unknown fields are general', () => {
    const items = locateViolations([
      v('lines[1].amount', 'bad amount'), v('account_id', 'no account'), v('lines[0].account_id', 'gone line'), v('lines', 'no lines'), v('lines[1].note', 'odd field'),
    ], {headerFields: ['date_time', 'account_id'], lineFields: ['account_id', 'amount'], sentKeys: [5, 7], lineKeys: [3, 4, 7], text: (x) => x.message})
    expect(items).toEqual([
      {text: 'bad amount', field: 'amount', line: 3},
      {text: 'no account', field: 'account_id'},
      {text: 'gone line'},
      {text: 'no lines'},
      {text: 'odd field'},
    ])
  })
})

describe('sortViolations and violationMessage', () => {
  it('puts the header first (caption order), then lines by number and column, then general ones', () => {
    const sorted = sortViolations([
      {text: 'general'}, {text: 'l2 amount', field: 'amount', line: 2}, {text: 'l2 account', field: 'account_id', line: 2},
      {text: 'l1 amount', field: 'amount', line: 1}, {text: 'account', field: 'account_id'}, {text: 'date', field: 'date_time'},
    ], captions)
    expect(sorted.map((x) => x.text)).toEqual(['date', 'account', 'l1 amount', 'l2 account', 'l2 amount', 'general'])
  })

  it('says where the error is', () => {
    expect(violationMessage({text: 'Bad.', field: 'account_id', line: 3}, captions, tr)).toBe('Line 3, Corresponding account: Bad.')
    expect(violationMessage({text: 'Bad.', field: 'note', line: 2}, captions, tr)).toBe('Line 2: Bad.')
    expect(violationMessage({text: 'Bad.', field: 'account_id'}, captions, tr)).toBe('Account: Bad.')
    expect(violationMessage({text: 'Bad.'}, captions, tr)).toBe('Bad.')
  })
})

describe('useViolationReport', () => {
  it('opens only when the call brought new violations; the title follows the action', async () => {
    let list: readonly Violation[] = []
    const items = (): {text: string}[] => list.map((x) => ({text: x.message}))
    const r = useViolationReport({tr, captions, items, source: () => list, root: () => null})
    await r.run(async () => undefined, 'save')
    expect(r.view.value).toBeNull()
    await r.run(async () => {
      list = [v('lines', 'No lines.')]
      return {id: '1'}
    }, (res) => (res.id ? 'post' : 'save'))
    expect(r.view.value).toEqual({title: 'The document was not posted', lines: ['No lines.']})
    await r.close()
    expect(r.view.value).toBeNull()
    // те же нарушения (вызов без ответа backend) окно не открывают
    await r.run(async () => undefined, 'save')
    expect(r.view.value).toBeNull()
  })
})

describe('focusViolation', () => {
  it('focuses the invalid cell of the line or the first invalid header field', () => {
    const root = document.createElement('div')
    root.innerHTML = `
      <div class="field"><input id="h1"></div>
      <div class="field invalid"><input id="h2" readonly><input id="h3"></div>
      <table data-grid-nav><tbody>
        <tr><td><input id="a1"></td><td><input id="b1"></td></tr>
        <tr><td><input id="a2"></td><td><input id="b2"><p role="alert">x</p></td></tr>
      </tbody></table>`
    document.body.appendChild(root)
    focusViolation(root, {text: '', field: 'amount', line: 2})
    expect(document.activeElement?.id).toBe('b2')
    focusViolation(root, {text: '', field: 'account_id'})
    expect(document.activeElement?.id).toBe('h3')
    // строка без отметки ошибки: первое поле строки
    focusViolation(root, {text: '', field: 'amount', line: 1})
    expect(document.activeElement?.id).toBe('a1')
    root.remove()
  })
})
