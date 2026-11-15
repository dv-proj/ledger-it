<script setup lang="ts">
import AboutDialog from './AboutDialog.vue'
import MessageDialog from './MessageDialog.vue'
import {useDialogs} from './store'

const {message, aboutOpen, closeMessage, closeAbout} = useDialogs()
</script>

<template>
  <AboutDialog v-if="aboutOpen" @close="closeAbout"/>
  <MessageDialog v-if="message" :title="message.title" :text="message.text" @close="closeMessage"/>
</template>
