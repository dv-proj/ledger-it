<script setup lang="ts">
import AboutDialog from './AboutDialog.vue'
import ConfirmDialog from './ConfirmDialog.vue'
import CreateDatabaseDialog from './CreateDatabaseDialog.vue'
import MessageDialog from './MessageDialog.vue'
import CounterpartiesDialog from '@/counterparties/CounterpartiesDialog.vue'
import CurrenciesDialog from '@/currencies/CurrenciesDialog.vue'
import RatesDialog from '@/rates/RatesDialog.vue'
import SettingsDialog from './SettingsDialog.vue'
import {useDialogs} from './store'

const {message, confirm, aboutOpen, createDbOpen, settingsOpen, ratesOpen, currenciesOpen, counterpartiesOpen, closeMessage, answerConfirm, closeAbout, closeCreateDatabase, closeSettings, closeRates, closeCurrencies, closeCounterparties} = useDialogs()
</script>

<template>
  <AboutDialog v-if="aboutOpen" @close="closeAbout"/>
  <CreateDatabaseDialog v-if="createDbOpen" @close="closeCreateDatabase"/>
  <SettingsDialog v-if="settingsOpen" @close="closeSettings"/>
  <RatesDialog v-if="ratesOpen" @close="closeRates"/>
  <CurrenciesDialog v-if="currenciesOpen" @close="closeCurrencies"/>
  <CounterpartiesDialog v-if="counterpartiesOpen" @close="closeCounterparties"/>
  <ConfirmDialog v-if="confirm" :title="confirm.title" :text="confirm.text" :confirm-label="confirm.confirmLabel" @answer="answerConfirm"/>
  <MessageDialog v-if="message" :title="message.title" :text="message.text" @close="closeMessage"/>
</template>
