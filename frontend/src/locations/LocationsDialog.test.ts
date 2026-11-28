import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import type {Location} from '@/api/gen/location'
import {accountService, databaseService, locationService} from '@/api/rpc'
import {acc} from '@/accounts/testData'
import {choose, openPicker, pickerValues} from '@/components/pickerTest'
import {useShell} from '@/shell/store'
import {settings} from '@/batches/testData'
import {useDialogs} from '@/dialogs/store'
import {setLanguage} from '@/i18n'
import LocationsDialog from './LocationsDialog.vue'

vi.mock('@/api/shell')
vi.mock('@/api/rpc', () => ({
  locationService: {listLocations: vi.fn(), createLocation: vi.fn(), updateLocation: vi.fn(), deleteLocation: vi.fn()},
  accountService: {listAccounts: vi.fn()},
  databaseService: {getSettings: vi.fn()},
}))

// Счета: 41 (виртуальный) -> 41:01, торговый 99
const accounts = [
  acc('10', '0', 0, {code: '41', name: 'Goods', is_virtual: true, has_children: true}),
  acc('11', '10', 1, {code: '01', name: 'Main goods'}),
  acc('12', '0', 0, {code: '99', name: 'Trading', is_trading: true}),
]

const loc = (id: string, over: Partial<Location> = {}): Location => ({id, code: `C${id}`, name: `Name ${id}`, has_stocks: false, has_operations: false, account: undefined, currency: undefined, ...over})
const data = [loc('1'), loc('2'), loc('3')]

describe('LocationsDialog', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    useDialogs().closeMessage()
    useDialogs().answerConfirm(false)
    setLanguage('en_US')
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: data})
    vi.mocked(accountService.listAccounts).mockResolvedValue({accounts})
  })

  const mountDialog = async () => {
    const w = mount(LocationsDialog, {attachTo: document.body})
    await flushPromises()
    return w
  }
  const root = (w: Awaited<ReturnType<typeof mountDialog>>) => w.find('.locations')
  const answer = async (ok: boolean) => {
    await flushPromises()
    useDialogs().answerConfirm(ok)
    await flushPromises()
  }

  it('renders a flat list with code and name, selects the first row and focuses the table', async () => {
    const w = await mountDialog()
    expect(w.find('.dialog-title-text').text()).toBe('Storage locations (Warehouses)')
    expect(w.findAll('th').map((h) => h.text())).toEqual(['Code', 'Name', 'Account'])
    expect(w.findAll('tbody tr').map((r) => r.findAll('td').map((c) => c.text()))).toEqual([['C1', 'Name 1', ''], ['C2', 'Name 2', ''], ['C3', 'Name 3', '']])
    expect(w.findAll('tbody tr')[0]!.classes()).toContain('selected')
    expect(document.activeElement).toBe(w.find('.table-wrap').element)
    w.unmount()
  })

  it('shows the empty text and the hotkeys in the buttons', async () => {
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: []})
    const w = await mountDialog()
    expect(w.find('tr.empty').text()).toBe('No storage locations (warehouses).')
    expect(w.findAll('footer button').map((b) => b.text())).toEqual(['New', 'Edit', 'Delete', 'Refresh', 'Close'])
    expect(w.findAll('footer button')[1]!.attributes('disabled')).toBeDefined()
    w.unmount()
  })

  it('moves the selection with arrows, opens the editor with F2, F7 and Enter', async () => {
    const w = await mountDialog()
    await w.find('.table-wrap').trigger('keydown', {key: 'ArrowDown'})
    expect(w.findAll('tbody tr')[1]!.classes()).toContain('selected')
    await root(w).trigger('keydown', {key: 'F2'})
    expect(document.body.textContent).toContain('New storage location (Warehouse)')
    w.unmount()

    const w2 = await mountDialog()
    await root(w2).trigger('keydown', {key: 'F7'})
    expect(document.body.textContent).toContain('Edit storage location (Warehouse)')
    expect((document.body.querySelectorAll('input:not([type=checkbox]):not(.filter-input)')[0] as HTMLInputElement).value).toBe('C1')
    w2.unmount()

    const w3 = await mountDialog()
    await w3.find('.table-wrap').trigger('keydown', {key: 'Enter'})
    expect(document.body.textContent).toContain('Edit storage location (Warehouse)')
    w3.unmount()
  })

  it('F5 reloads the list', async () => {
    const w = await mountDialog()
    await root(w).trigger('keydown', {key: 'F5'})
    await flushPromises()
    expect(locationService.listLocations).toHaveBeenCalledTimes(2)
    w.unmount()
  })

  it('creates a location, reloads and selects it', async () => {
    vi.mocked(locationService.createLocation).mockResolvedValue({location: loc('4'), violations: []})
    const w = await mountDialog()
    await root(w).trigger('keydown', {key: 'F2'})
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: [...data, loc('4')]})
    const editor = w.findComponent({name: 'LocationEditDialog'})
    await editor.findAll('input')[0]!.setValue('C4')
    await editor.findAll('input')[1]!.setValue(' Name 4 ')
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(locationService.createLocation).toHaveBeenCalledWith({code: 'C4', name: 'Name 4', account_id: '0'})
    expect(w.findAll('tbody tr')).toHaveLength(4)
    expect(w.findAll('tbody tr')[3]!.classes()).toContain('selected')
    expect(document.activeElement).toBe(w.find('.table-wrap').element)
    w.unmount()
  })

  it('shows the location account with the DB code separator', async () => {
    vi.mocked(databaseService.getSettings).mockResolvedValue({...settings, code_separator: '.'})
    await useShell().refreshSettings()
    vi.mocked(locationService.listLocations).mockResolvedValue({locations: [loc('1', {account: {id: '11', full_code: '41~01', name: 'Main goods'}}), loc('2')]})
    const w = await mountDialog()
    expect(w.findAll('tbody td[data-test=account]').map((c) => c.text())).toEqual(['41.01 Main goods', ''])
    w.unmount()
    vi.mocked(databaseService.getSettings).mockResolvedValue(settings)
    await useShell().refreshSettings()
  })

  it('offers ordinary accounts, sends the chosen account and shows the account violation', async () => {
    vi.mocked(locationService.updateLocation).mockResolvedValue({
      location: undefined, violations: [{field: 'account_id', key: 'error.location_account_locked', params: {}, message: 'raw'}],
    })
    const w = await mountDialog()
    await root(w).trigger('keydown', {key: 'F7'})
    await flushPromises()
    const editor = w.findComponent({name: 'LocationEditDialog'})
    const field = editor.find('[data-test=account]')
    await openPicker(field)
    expect(pickerValues()).toEqual(['', '11'])
    await choose(field, '11')
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(locationService.updateLocation).toHaveBeenCalledWith({id: '1', location: {code: 'C1', name: 'Name 1', account_id: '11'}})
    expect(editor.find('.error').text()).toBe('The location account cannot be changed while the location holds stock.')
    w.unmount()
  })

  it('shows violations from the API at the fields of the editor and keeps it open', async () => {
    vi.mocked(locationService.createLocation).mockResolvedValue({
      location: undefined,
      violations: [
        {field: 'code', key: 'error.location_code_duplicate', params: {code: 'C1'}, message: 'raw'},
        {field: 'name', key: 'error.location_name_required', params: {}, message: 'raw'},
      ],
    })
    const w = await mountDialog()
    await root(w).trigger('keydown', {key: 'F2'})
    const editor = w.findComponent({name: 'LocationEditDialog'})
    await editor.find('form').trigger('submit')
    await flushPromises()
    expect(editor.findAll('.error').map((e) => e.text())).toEqual(['A location with the code C1 already exists.', 'The location name is required.'])
    expect(w.findComponent({name: 'LocationEditDialog'}).exists()).toBe(true)
    w.unmount()
  })

  it('removes the forbidden separator from the code input', async () => {
    const w = await mountDialog()
    await root(w).trigger('keydown', {key: 'F2'})
    const input = w.findComponent({name: 'LocationEditDialog'}).findAll('input')[0]!
    await input.setValue('a~b')
    expect((input.element as HTMLInputElement).value).toBe('ab')
    w.unmount()
  })

  describe('deleting', () => {
    it('asks for confirmation, deletes, reloads and selects the neighbour', async () => {
      vi.mocked(locationService.deleteLocation).mockResolvedValue({violations: []})
      const w = await mountDialog()
      await w.findAll('tbody tr')[2]!.trigger('click')
      await root(w).trigger('keydown', {key: 'F8'})
      await flushPromises()
      expect(useDialogs().confirm.value?.text).toContain('C3 Name 3')
      vi.mocked(locationService.listLocations).mockResolvedValue({locations: data.slice(0, 2)})
      await answer(true)
      expect(locationService.deleteLocation).toHaveBeenCalledWith({id: '3'})
      expect(w.findAll('tbody tr')).toHaveLength(2)
      expect(w.findAll('tbody tr')[1]!.classes()).toContain('selected')
      w.unmount()
    })

    it('does nothing when cancelled', async () => {
      const w = await mountDialog()
      await w.findAll('footer button')[2]!.trigger('click')
      await answer(false)
      expect(locationService.deleteLocation).not.toHaveBeenCalled()
      w.unmount()
    })

    it('shows violations from the API in a message dialog', async () => {
      vi.mocked(locationService.deleteLocation).mockResolvedValue({
        violations: [{field: 'id', key: 'error.location_has_stocks', params: {id: '1'}, message: 'raw'}],
      })
      const w = await mountDialog()
      await root(w).trigger('keydown', {key: 'F8'})
      await answer(true)
      expect(useDialogs().message.value).toEqual({title: 'Cannot delete the storage location (Warehouse)', text: 'The location holds stock balances.'})
      w.unmount()
    })

    it('handles F8 while typing in an input', async () => {
      const w = await mountDialog()
      const input = document.createElement('input')
      root(w).element.appendChild(input)
      await root(w).find('input').trigger('keydown', {key: 'F8'})
      await flushPromises()
      expect(useDialogs().confirm.value).not.toBeNull()
      w.unmount()
    })
  })

  it('pick mode: focuses the filter, hides non-matching rows and picks with Enter from the filter', async () => {
    const w = mount(LocationsDialog, {props: {pickMode: true}, attachTo: document.body})
    await flushPromises()
    const filter = w.find('[data-test=filter]')
    expect(document.activeElement).toBe(filter.element)
    await filter.setValue('name 3')
    expect(w.findAll('tbody tr').map((r) => r.findAll('td')[0]!.text())).toEqual(['C3'])
    expect(w.findAll('tbody tr')[0]!.classes()).toContain('selected')
    await filter.trigger('keydown', {key: 'Enter'})
    expect(w.emitted('pick')).toEqual([['3']])
    await filter.setValue('')
    await filter.trigger('keydown', {key: 'ArrowDown'})
    expect(w.findAll('tbody tr')).toHaveLength(3)
    w.unmount()
  })
})
