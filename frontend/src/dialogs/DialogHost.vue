<script setup lang="ts">
import AboutDialog from './AboutDialog.vue'
import CreateDatabaseDialog from './CreateDatabaseDialog.vue'
import MessageDialog from './MessageDialog.vue'
import {useDialogs} from './store'

const {message, aboutOpen, createDbOpen, closeMessage, closeAbout, closeCreateDatabase} = useDialogs()
</script>

<template>
  <AboutDialog v-if="aboutOpen" @close="closeAbout"/>
  <CreateDatabaseDialog v-if="createDbOpen" @close="closeCreateDatabase"/>
  <MessageDialog v-if="message" :title="message.title" :text="message.text" @close="closeMessage"/>
</template>
