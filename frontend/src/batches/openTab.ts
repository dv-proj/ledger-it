import {useTabs} from '@/tabs/store'
import {registerTab} from '@/tabs/restore'
import BatchesTab from './BatchesTab.vue'

export const BATCHES_TAB_ID = 'batches'

// Открывает вкладку проводок или активирует уже открытую (вкладку можно закрыть)
export function openBatchesTab(): void {
  useTabs().open({id: BATCHES_TAB_ID, titleKey: 'tabs.batches', component: BatchesTab, closable: true})
}

registerTab(BATCHES_TAB_ID, openBatchesTab)
