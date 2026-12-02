<script setup lang="ts">
import AccountsDialog from '@/accounts/AccountsDialog.vue'
import AnalyticSetPickDialog from '@/analytics/AnalyticSetPickDialog.vue'
import AnalyticSetsDialog from '@/analytics/AnalyticSetsDialog.vue'
import AnalyticsDialog from '@/analytics/AnalyticsDialog.vue'
import AnalyticValuesDialog from '@/analytics/AnalyticValuesDialog.vue'
import AboutDialog from './AboutDialog.vue'
import ConfirmDialog from './ConfirmDialog.vue'
import CreateDatabaseDialog from './CreateDatabaseDialog.vue'
import MessageDialog from './MessageDialog.vue'
import EnumItemsDialog from '@/enums/EnumItemsDialog.vue'
import CurrenciesDialog from '@/currencies/CurrenciesDialog.vue'
import ItemsDialog from '@/items/ItemsDialog.vue'
import ItemLotPickDialog from '@/itemlots/ItemLotPickDialog.vue'
import LocationsDialog from '@/locations/LocationsDialog.vue'
import RecountDialog from '@/recount/RecountDialog.vue'
import RatesDialog from '@/rates/RatesDialog.vue'
import SalaryAccountsDialog from '@/salaryaccounts/SalaryAccountsDialog.vue'
import UnitsDialog from '@/units/UnitsDialog.vue'
import SettingsDialog from './SettingsDialog.vue'
import {useDialogs} from './store'

const {message, confirm, aboutOpen, createDbOpen, settingsOpen, ratesOpen, currenciesOpen, locationsOpen, unitsOpen, itemsOpen, salaryAccountsOpen, analyticsOpen, analyticValuesOpen, analyticSetsOpen, enumCode, recountPreset, pickers, finishPick, closeMessage, answerConfirm, closeAbout, closeCreateDatabase, closeSettings, closeRates, closeCurrencies, closeLocations, closeUnits, closeItems, closeSalaryAccounts, closeAnalytics, closeAnalyticValues, closeAnalyticSets, closeEnum, closeRecount} = useDialogs()
</script>

<template>
  <AboutDialog v-if="aboutOpen" @close="closeAbout"/>
  <CreateDatabaseDialog v-if="createDbOpen" @close="closeCreateDatabase"/>
  <SettingsDialog v-if="settingsOpen" @close="closeSettings"/>
  <RatesDialog v-if="ratesOpen" @close="closeRates"/>
  <CurrenciesDialog v-if="currenciesOpen" @close="closeCurrencies"/>
  <LocationsDialog v-if="locationsOpen" @close="closeLocations"/>
  <UnitsDialog v-if="unitsOpen" @close="closeUnits"/>
  <ItemsDialog v-if="itemsOpen" @close="closeItems"/>
  <SalaryAccountsDialog v-if="salaryAccountsOpen" @close="closeSalaryAccounts"/>
  <AnalyticsDialog v-if="analyticsOpen" @close="closeAnalytics"/>
  <AnalyticValuesDialog v-if="analyticValuesOpen" @close="closeAnalyticValues"/>
  <AnalyticSetsDialog v-if="analyticSetsOpen" @close="closeAnalyticSets"/>
  <!-- Ключ - код: смена перечисления открывает окно заново -->
  <EnumItemsDialog v-if="enumCode" :key="enumCode" :code="enumCode" @close="closeEnum"/>
  <RecountDialog v-if="recountPreset" :preset="recountPreset" @close="closeRecount"/>
  <!-- Окна справочников в режиме выбора: отдельный слой после остальных окон, чтобы показываться поверх вызвавшего их диалога -->
  <template v-for="p in pickers" :key="p.key">
    <UnitsDialog v-if="p.kind === 'units'" pick-mode @pick="finishPick(p.key, $event)" @close="finishPick(p.key, null)"/>
    <CurrenciesDialog v-else-if="p.kind === 'currencies'" pick-mode @pick="finishPick(p.key, $event)" @close="finishPick(p.key, null)"/>
    <ItemsDialog v-else-if="p.kind === 'itemGroups'" pick-mode @pick="finishPick(p.key, $event)" @close="finishPick(p.key, null)"/>
    <ItemsDialog v-else-if="p.kind === 'items'" pick-mode pick-target="item" @pick="finishPick(p.key, $event)" @close="finishPick(p.key, null)"/>
    <LocationsDialog v-else-if="p.kind === 'locations'" pick-mode @pick="finishPick(p.key, $event)" @close="finishPick(p.key, null)"/>
    <SalaryAccountsDialog v-else-if="p.kind === 'salaryAccounts'" pick-mode @pick="finishPick(p.key, $event)" @close="finishPick(p.key, null)"/>
    <AnalyticSetPickDialog v-else-if="p.kind === 'analyticSets'" :set-id="p.context" @pick="finishPick(p.key, $event)" @close="finishPick(p.key, null)"/>
    <AnalyticValuesDialog v-else-if="p.kind === 'analyticValues'" pick-mode :analytic-id="p.context" @pick="finishPick(p.key, $event)" @close="finishPick(p.key, null)"/>
    <AccountsDialog v-else-if="p.kind === 'accounts'" @pick="finishPick(p.key, $event)" @close="finishPick(p.key, null)"/>
    <ItemLotPickDialog v-else-if="p.kind === 'itemLots'" :context="p.context ?? ''" @pick="finishPick(p.key, $event)" @close="finishPick(p.key, null)"/>
  </template>
  <ConfirmDialog v-if="confirm" :title="confirm.title" :text="confirm.text" :confirm-label="confirm.confirmLabel" @answer="answerConfirm"/>
  <MessageDialog v-if="message" :title="message.title" :text="message.text" @close="closeMessage"/>
</template>
