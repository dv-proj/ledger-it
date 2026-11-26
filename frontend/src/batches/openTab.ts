import {useTabs} from '@/tabs/store'
import {registerTab} from '@/tabs/restore'
import BatchesTab from './BatchesTab.vue'
import {postBatchFocusRequest} from './focusRequest'
import {WINDOW_ICONS} from '@/icons/windows'

export const BATCHES_TAB_ID = 'batches'

// Открывает вкладку проводок или активирует уже открытую (вкладку можно закрыть)
export function openBatchesTab(): void {
  useTabs().open({id: BATCHES_TAB_ID, titleKey: 'tabs.batches', icon: WINDOW_ICONS.batches, component: BatchesTab, closable: true})
}

// Открывает вкладку проводок и выбирает в ней операцию id (если ее скрывает фильтр, фильтр сбрасывается)
export function openBatch(id: string): void {
  postBatchFocusRequest(id)
  openBatchesTab()
}

registerTab(BATCHES_TAB_ID, openBatchesTab)
