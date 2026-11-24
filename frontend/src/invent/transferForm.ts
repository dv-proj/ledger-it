import type {InventJournal} from '@/api/gen/invent'
import {TRANSFER_OPERATION} from './inventForm'
import {useStockOutForm} from './writeoffForm'

// Форма журнала перемещения номенклатур: источник (склад + счет) и получатель (склад + счет); остатки и автоподбор суммы строки - как у списания
export const useTransferForm = (journal?: InventJournal) => useStockOutForm(journal, TRANSFER_OPERATION)
