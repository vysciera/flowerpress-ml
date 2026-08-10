<script setup>
defineProps({
  asset: { type: Object, required: true },
  disabled: { type: Boolean, default: false },
  titlePlaceholder: { type: String, default: '' },
  presentationOptions: { type: Array, default: () => [] },
})
</script>

<template>
  <div class="asset-fields">
    <label>title<input v-model="asset.title" :placeholder="titlePlaceholder" :disabled="disabled"></label>
    <label>date<input v-model="asset.date" :disabled="disabled"></label>
    <label>creator / credit<input v-model="asset.creator" :disabled="disabled"></label>
    <label>presentation<select v-model="asset.display_mode" :disabled="disabled"><option v-for="mode in presentationOptions" :key="mode.value" :value="mode.value">{{ mode.label }}</option></select></label>
    <label class="span-two">description<textarea v-model="asset.description" rows="3" :disabled="disabled"></textarea></label>
    <label><input v-model="asset.download_enabled" type="checkbox" :disabled="disabled">allow original download</label>
  </div>
</template>
