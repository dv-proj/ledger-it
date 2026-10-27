// Быстрое добавление элемента справочника из поля выбора (без выхода из текущего диалога): какие сущности можно
// добавить и подписи кнопок. Диалоги создания показывает QuickCreate.vue, кнопки — PickerAddRow.vue.
export type QuickEntity = 'account' | 'commodity' | 'counterparty' | 'counterparty_kind' | 'warehouse'

// quickLabelKey — ключ перевода подписи кнопки «Добавить …» для сущности.
export const quickLabelKey = (entity: QuickEntity) => 'quick.add.' + entity
