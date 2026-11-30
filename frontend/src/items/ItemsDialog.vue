<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, nextTick, onMounted, type Ref, ref, watch} from 'vue'
import type {Item} from '@/api/gen/item'
import type {ItemGroup} from '@/api/gen/itemgroup'
import {defaultParentId} from '@/accounts/accountForm'
import {usePick} from '@/catalog/usePick'
import CatalogFrame from '@/catalog/CatalogFrame.vue'
import FilterInput from '@/catalog/FilterInput.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {useColumnWidths} from '@/table/useColumnWidths'
import ItemEditDialog from './ItemEditDialog.vue'
import GroupDetails from './GroupDetails.vue'
import ItemGroupEditDialog from './ItemGroupEditDialog.vue'
import {fullCodeText} from './groupOptions'
import {useItemGroupList} from './groupList'
import {useItemList} from './itemList'
import {itemsPosition, watchItemsPositionReset} from './itemsPosition'
import {useSplit} from './useSplit'

// pickMode - окно открыто для выбора (см. catalog/usePick.ts): по умолчанию группы номенклатуры, при pickTarget="item" - самой номенклатуры;
// id выбранной записи уходит в pick
const props = defineProps<{ pickMode?: boolean; pickTarget?: 'group' | 'item'; asTab?: boolean }>()
const emit = defineEmits<{ close: []; pick: [id: string] }>()

const {t} = useI18n()
const dialogs = useDialogs()
const shell = useShell()
const groups = useItemGroupList()
const {rows, selectedId: groupId, selected: group, isCollapsed} = groups
const items = useItemList(groupId)
const {selectedId: itemId, selected: item} = items

// Редакторы: null - закрыт; без group/item - новая запись (группа по умолчанию - выбранная)
const groupEditor = ref<{ group?: ItemGroup; parentId?: string } | null>(null)
const itemEditor = ref<{ item?: Item } | null>(null)

// Столбцы таблиц: стабильные ключи для сохранения ширин
const groupColumns = [
  {key: 'code', defaultWidth: 130, minWidth: 40},
  {key: 'name', defaultWidth: 200, minWidth: 40},
]
const itemColumns = [
  {key: 'sku', defaultWidth: 110, minWidth: 40},
  {key: 'name', defaultWidth: 220, minWidth: 40},
  {key: 'group', defaultWidth: 110, minWidth: 40},
  {key: 'type', defaultWidth: 110, minWidth: 40},
  {key: 'unit', defaultWidth: 70, minWidth: 40},
]
const {colStyle: groupColStyle, tableStyle: groupTableStyle, resizerProps: groupResizer} = useColumnWidths('item_groups', groupColumns)
const {colStyle: itemColStyle, tableStyle: itemTableStyle, resizerProps: itemResizer} = useColumnWidths('items', itemColumns)
const INDENT_PX = 16

// Разделитель панелей: ширина левой панели запоминается между запусками
const SPLITTER_PX = 8
const windowEl = ref<HTMLElement | null>(null)
const groupsPane = ref<HTMLElement | null>(null)
const split = useSplit(windowEl, groupsPane, SPLITTER_PX)

const groupsEl = ref<HTMLElement | null>(null)
const itemsEl = ref<HTMLElement | null>(null)
// Панель, в которой последний раз был фокус: хоткеи F2/F7/F8 действуют на ее записи
const activePane = ref<'groups' | 'items'>('groups')
const focusGroups = (): void => void nextTick(() => groupsEl.value?.focus())
const focusItems = (): void => void nextTick(() => itemsEl.value?.focus())

// Позиция восстанавливается при повторном открытии окна: перезагрузка списков сохраняет выбор, если запись осталась
watchItemsPositionReset()
groupId.value = itemsPosition.groupId
itemId.value = itemsPosition.itemId
watch(groupId, (v) => {
  itemsPosition.groupId = v
})
watch(itemId, (v) => {
  itemsPosition.itemId = v
})

onMounted(async () => {
  await groups.init()
  // Без групп выбор не меняется и список номенклатуры сам не загрузится
  if (!groupId.value) await items.reload()
})

// После закрытия редакторов фокус возвращается к своей таблице
watch(groupEditor, (v) => {
  if (!v) focusGroups()
})
watch(itemEditor, (v) => {
  if (!v) focusItems()
})
// Выбранные строки прокручиваются в видимую область (и после загрузки - к восстановленной позиции)
const scrollSelected = (el: Ref<HTMLElement | null>): void =>
  void nextTick(() => {
    const row = el.value?.querySelector('tr.selected')
    if (row && typeof row.scrollIntoView === 'function') row.scrollIntoView({block: 'nearest'})
  })
for (const [id, el] of [[groupId, groupsEl], [itemId, itemsEl]] as const) watch(id, () => scrollSelected(el))
for (const [loaded, el] of [[groups.loaded, groupsEl], [items.loaded, itemsEl]] as const) {
  watch(loaded, (v) => {
    if (v) scrollSelected(el)
  })
}

const groupLabel = (g: ItemGroup): string => fullCodeText(g.code, shell.codeSeparator.value)
const hasGroup = computed(() => !!group.value)

// Родитель новой группы - тот же, что у выбранной; меняется в диалоге
const openNewGroup = (): void => {
  groupEditor.value = {parentId: defaultParentId(group.value)}
}
const openEditGroup = (): void => {
  if (group.value) groupEditor.value = {group: group.value}
}
const pickItems = computed(() => props.pickTarget === 'item')
const {picking: pickingGroup, chooseSelected: chooseGroup, activate: activateGroup} = usePick(() => props.pickMode && !pickItems.value, () => groupId.value, (id) => emit('pick', id), openEditGroup)
const openNewItem = (): void => {
  itemEditor.value = {}
}
const openEditItem = (): void => {
  if (item.value) itemEditor.value = {item: item.value}
}
const {picking: pickingItem, chooseSelected: chooseItem, activate: activateItem} = usePick(() => props.pickMode && pickItems.value, () => itemId.value, (id) => emit('pick', id), openEditItem)
const picking = computed(() => pickingGroup.value || pickingItem.value)
const chooseSelected = (): void => (pickingItem.value ? chooseItem() : chooseGroup())
// Начальный фокус: при выборе номенклатуры - строка поиска, при выборе группы - фильтр групп, иначе - дерево групп
const initialFocus = computed(() => (pickingItem.value ? '.search' : pickingGroup.value ? '.filter-input' : '.groups-table'))
watch(groups.filterText, () => groups.selectFirstMatch())

// Клавиши строки поиска: стрелки двигают выбор в списке номенклатуры; Enter при выборе номенклатуры - выбрать строку
// (сначала выполняется отложенный поиск), иначе - искать сразу
async function onSearchKeydown(e: KeyboardEvent): Promise<void> {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    items.move(e.key === 'ArrowDown' ? 1 : -1)
  } else if (e.key === 'Enter') {
    e.preventDefault()
    if (!pickingItem.value) {
      items.searchNow()
      return
    }
    await items.flushSearch()
    activateItem()
  }
}
const canChoose = computed(() => (pickingItem.value ? !!itemId.value : !!groupId.value))

async function removeGroup(): Promise<void> {
  await groups.removeSelected()
  focusGroups()
}

async function removeItem(): Promise<void> {
  await items.removeSelected()
  focusItems()
}

async function onGroupSaved(id: string): Promise<void> {
  groupEditor.value = null
  await groups.reload(id)
  // Сохраненная группа могла остаться выбранной, но поменять состав подгрупп
  await items.reload()
}

// Список групп перечитывается после работы с окном справочника в редакторе номенклатуры (группы могли измениться)
async function reloadGroups(): Promise<void> {
  await groups.reload()
  await items.reload()
}

async function onItemSaved(id: string): Promise<void> {
  itemEditor.value = null
  await items.reload(id)
}

// Горячие клавиши окна: F2 - создать, F7 - изменить, F8 - удалить запись активной панели, F5 - обновить; Esc обрабатывает BaseDialog
function onKeydown(e: KeyboardEvent): void {
  if (groupEditor.value || itemEditor.value || dialogs.confirm.value || dialogs.message.value) return
  const onGroups = activePane.value === 'groups'
  if (e.key === 'F8') {
    e.preventDefault()
    void (onGroups ? removeGroup() : removeItem())
  } else if (e.key === 'F2') {
    e.preventDefault()
    if (onGroups) openNewGroup()
    else openNewItem()
  } else if (e.key === 'F7') {
    e.preventDefault()
    if (onGroups) openEditGroup()
    else openEditItem()
  } else if (e.key === 'F5') {
    e.preventDefault()
    void groups.reload().then(() => items.reload())
  }
}

// Навигация, свертывание и Enter работают, когда фокус на таблице групп
function onGroupsKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'Enter') {
    e.preventDefault()
    activateGroup()
  } else if (groups.onKey(e.key)) {
    e.preventDefault()
  }
}

function onItemsKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    items.move(e.key === 'ArrowDown' ? 1 : -1)
  } else if (e.key === 'Enter') {
    e.preventDefault()
    activateItem()
  }
}
</script>

<template>
  <CatalogFrame :title="t('dialog.items.title')" bounds-key="items" reference="items" :pick-mode="pickMode" :as-tab="asTab" :initial-focus="initialFocus" default-width="min(1000px, 85vw)" default-height="min(600px, 85vh)"
              @close="emit('close')" @keydown="onKeydown">
    <div ref="windowEl" class="items-window" :class="{dragging: split.dragging.value}">
      <section ref="groupsPane" class="pane groups" :style="split.leftStyle.value" @focusin="activePane = 'groups'">
        <div class="bar">
          <button type="button" class="btn" data-test="group-new" :title="hotkeyHint(t, 'toolbar.hint.group_new', 'F2')" @click="openNewGroup">{{ t('item_groups.button.new') }}</button>
          <button type="button" class="btn" data-test="group-edit" :title="hotkeyHint(t, 'toolbar.hint.group_edit', 'F7')" :disabled="!hasGroup" @click="openEditGroup">{{ t('item_groups.button.edit') }}</button>
          <button type="button" class="btn" data-test="group-delete" :title="hotkeyHint(t, 'toolbar.hint.group_delete', 'F8')" :disabled="!hasGroup" @click="removeGroup">{{ t('item_groups.button.delete') }}</button>
        </div>
        <FilterInput v-if="pickingGroup" v-model="groups.filterText.value" :placeholder="t('dialog.filter.code_name')"
                     @move="(step) => groups.onKey(step > 0 ? 'ArrowDown' : 'ArrowUp')" @enter="activateGroup"/>
        <div ref="groupsEl" class="table-wrap groups-table" tabindex="0" @keydown="onGroupsKeydown">
          <table :style="groupTableStyle">
            <colgroup>
              <col v-for="c in groupColumns" :key="c.key" :style="groupColStyle(c.key)">
            </colgroup>
            <thead>
            <tr>
              <th class="resizable">{{ t('item_groups.column.code') }}<span class="col-resizer" v-bind="groupResizer('code')"/></th>
              <th class="resizable">{{ t('item_groups.column.name') }}<span class="col-resizer" v-bind="groupResizer('name')"/></th>
            </tr>
            </thead>
            <tbody>
            <tr v-for="g in rows" :key="g.id" :class="{selected: g.id === groupId}" :aria-selected="g.id === groupId"
                @click="groups.select(g.id)" @dblclick="groups.select(g.id); activateGroup()">
              <td>
                <span class="code" :style="{paddingLeft: `${g.level * INDENT_PX}px`}">
                  <button v-if="g.has_children" type="button" class="toggle" tabindex="-1" :aria-expanded="!isCollapsed(g.id)"
                          :aria-label="t(isCollapsed(g.id) ? 'accounts.expand' : 'accounts.collapse')"
                          @click.stop="groups.select(g.id); groups.toggle(g.id)" @dblclick.stop>{{ isCollapsed(g.id) ? '▸' : '▾' }}</button>
                  <span v-else class="toggle"/>{{ groupLabel(g) }}
                </span>
              </td>
              <td>{{ g.name }}</td>
            </tr>
            <tr v-if="rows.length === 0 && groups.loaded.value" class="empty">
              <td colspan="2">{{ t('item_groups.empty') }}</td>
            </tr>
            </tbody>
          </table>
        </div>
        <GroupDetails :group="group"/>
      </section>

      <div class="splitter" data-test="splitter" role="separator" aria-orientation="vertical" tabindex="0" :aria-label="t('items.splitter')"
           :aria-valuenow="split.left.value ?? undefined" @pointerdown="split.onPointerdown" @keydown="split.onKeydown"/>

      <section class="pane list" @focusin="activePane = 'items'">
        <div class="bar">
          <button type="button" class="btn" data-test="item-new" :title="hotkeyHint(t, 'toolbar.hint.ref_new', 'F2')" :disabled="!hasGroup" @click="openNewItem">{{ t('items.button.new') }}</button>
          <button type="button" class="btn" data-test="item-edit" :title="hotkeyHint(t, 'toolbar.hint.ref_edit', 'F7')" :disabled="!item" @click="openEditItem">{{ t('items.button.edit') }}</button>
          <button type="button" class="btn" data-test="item-delete" :title="hotkeyHint(t, 'toolbar.hint.ref_delete', 'F8')" :disabled="!item" @click="removeItem">{{ t('items.button.delete') }}</button>
          <label class="check">
            <input v-model="items.includeSubgroups.value" type="checkbox" data-test="include-subgroups">
            <span>{{ t('items.filter.include_subgroups') }}</span>
          </label>
          <input v-model="items.search.value" type="text" class="search" data-test="search" autocomplete="off" :placeholder="t('items.filter.search')"
                 :aria-label="t('items.filter.search')" @keydown="onSearchKeydown">
        </div>
        <div ref="itemsEl" class="table-wrap items-table" tabindex="0" @keydown="onItemsKeydown">
          <table :style="itemTableStyle">
            <colgroup>
              <col v-for="c in itemColumns" :key="c.key" :style="itemColStyle(c.key)">
            </colgroup>
            <thead>
            <tr>
              <th class="resizable">{{ t('items.column.sku') }}<span class="col-resizer" v-bind="itemResizer('sku')"/></th>
              <th class="resizable">{{ t('items.column.name') }}<span class="col-resizer" v-bind="itemResizer('name')"/></th>
              <th class="resizable">{{ t('items.column.group') }}<span class="col-resizer" v-bind="itemResizer('group')"/></th>
              <th class="resizable">{{ t('items.column.type') }}<span class="col-resizer" v-bind="itemResizer('type')"/></th>
              <th class="resizable">{{ t('items.column.unit') }}<span class="col-resizer" v-bind="itemResizer('unit')"/></th>
            </tr>
            </thead>
            <tbody>
            <tr v-for="i in items.items.value" :key="i.id" :class="{selected: i.id === itemId}" :aria-selected="i.id === itemId"
                @click="items.select(i.id)" @dblclick="items.select(i.id); activateItem()">
              <td>{{ i.sku }}</td>
              <td>{{ i.name }}</td>
              <td>{{ fullCodeText(i.group?.full_code ?? '', shell.codeSeparator.value) }}</td>
              <td>{{ i.type?.label }}</td>
              <td>{{ i.unit?.code }}</td>
            </tr>
            <tr v-if="items.items.value.length === 0 && items.loaded.value" class="empty">
              <td colspan="5">{{ t('items.empty') }}</td>
            </tr>
            </tbody>
          </table>
        </div>
      </section>
    </div>
    <template #footer>
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.refresh', 'F5')" :disabled="groups.loading.value || items.loading.value" @click="groups.reload().then(() => items.reload())">{{ t('items.button.refresh') }}</button>
      <button v-if="picking" type="button" class="btn" data-test="pick" :title="hotkeyHint(t, 'dialog.hint.select', 'Enter')" :disabled="!canChoose" @click="chooseSelected">{{ t('dialog.select') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t(picking ? 'dialog.cancel' : 'dialog.close') }}</button>
    </template>
  </CatalogFrame>
  <ItemGroupEditDialog v-if="groupEditor" :group="groupEditor.group" :items="groups.items.value" :parent-id="groupEditor.parentId" :reload-groups="reloadGroups" @close="groupEditor = null" @saved="onGroupSaved"/>
  <ItemEditDialog v-if="itemEditor" :item="itemEditor.item" :groups="groups.items.value" :group-id="groupId" :reload-groups="reloadGroups" @close="itemEditor = null" @saved="onItemSaved"/>
</template>

<style scoped>
.items-window { flex: 1; min-height: 240px; display: flex; }
.items-window.dragging { user-select: none; cursor: col-resize; }
.pane { display: flex; flex-direction: column; gap: 6px; min-width: 0; min-height: 0; }
.groups { flex: 0 0 38%; }
.splitter { flex: none; width: 8px; cursor: col-resize; touch-action: none; background: linear-gradient(var(--border), var(--border)) center / 1px 100% no-repeat; }
.splitter:hover, .splitter:focus-visible, .dragging .splitter { background-color: var(--hover); }
.list { flex: 1; }
.bar { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.check { display: flex; align-items: center; gap: 4px; margin-left: 6px; white-space: nowrap; }
.search { flex: 1; min-width: 120px; width: auto; }
.table-wrap { flex: 1; min-height: 0; }
table { table-layout: fixed; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
.code { display: inline-flex; align-items: center; }
.toggle { display: inline-block; width: 16px; padding: 0; border: 0; background: none; color: inherit; font: inherit; text-align: center; cursor: pointer; }
</style>
