<script setup>
import { onMounted, ref } from 'vue'
import { api } from '../lib/api.js'
import { renderMarkdown } from '../lib/text.js'
import { routeClick } from '../state/router.js'
import { session } from '../state/session.js'

const exhibitions = ref([])
const error = ref('')

onMounted(async () => {
  try { exhibitions.value = (await api('/api/exhibitions')).exhibitions || [] }
  catch (caught) { error.value = caught.message }
})

function cover(exhibition) {
  const first = exhibition.items?.[0]
  return first?.image || first?.project?.thumbnail_image || null
}
function dateRange(exhibition) {
  const starts = exhibition.starts_at ? new Date(exhibition.starts_at) : null
  const ends = exhibition.ends_at ? new Date(exhibition.ends_at) : null
  const validStart = starts && Number.isFinite(starts.getTime()) && starts.getUTCFullYear() > 1
  const validEnd = ends && Number.isFinite(ends.getTime()) && ends.getUTCFullYear() > 1
  if (!validStart && !validEnd) return ''
  const format = (date) => date.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' })
  if (validStart && validEnd) return `${format(starts)} — ${format(ends)}`
  return validStart ? `from ${format(starts)}` : `through ${format(ends)}`
}
</script>

<template>
  <section class="exhibitions-index exhibitions-index--refreshed">
    <header class="archive-index-header exhibition-index-header">
      <div><h1>exhibitions/</h1><p>temporary arrangements drawn from the archive.</p></div>
      <div class="archive-index-meta"><span>{{ exhibitions.length }} public arrangement{{ exhibitions.length === 1 ? '' : 's' }}</span></div>
    </header>

    <p v-if="error" class="field-error">{{ error }}</p>
    <div v-else class="exhibition-catalog">
      <article v-for="(exhibition, index) in exhibitions" :key="exhibition.id" class="exhibition-catalog-item" :class="{ reverse: index % 2 === 1 }">
        <a class="exhibition-catalog-cover" :href="exhibition.link_url" @click="routeClick($event, exhibition.link_url)">
          <img v-if="cover(exhibition)" :src="cover(exhibition).url" :srcset="cover(exhibition).srcset || undefined" :alt="cover(exhibition).alt_text || exhibition.title">
          <span v-else>no image</span>
        </a>
        <div class="exhibition-catalog-copy">
          <small>exhibition {{ String(index + 1).padStart(2, '0') }}</small>
          <h2><a :href="exhibition.link_url" @click="routeClick($event, exhibition.link_url)">{{ exhibition.title }}</a></h2>
          <div v-if="exhibition.text" class="markdown-body exhibition-catalog-intro" v-html="renderMarkdown(exhibition.text)"></div>
          <footer><span>{{ exhibition.items?.length || 0 }} work{{ exhibition.items?.length === 1 ? '' : 's' }}</span><i v-if="dateRange(exhibition)">{{ dateRange(exhibition) }}</i><span class="exhibition-index-actions"><a v-if="session.authenticated" class="html-button" :href="`/account/exhibitions?edit=${encodeURIComponent(exhibition.slug)}`" @click="routeClick($event, `/account/exhibitions?edit=${encodeURIComponent(exhibition.slug)}`)">edit</a><a :href="exhibition.link_url" @click="routeClick($event, exhibition.link_url)">open arrangement →</a></span></footer>
        </div>
      </article>
      <div v-if="!exhibitions.length" class="empty-state compact-empty"><span class="info-icon">i</span><h2>no public exhibitions</h2><p>Published arrangements will appear here.</p></div>
    </div>
  </section>
</template>
