<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../lib/api.js'
import { renderMarkdown } from '../lib/text.js'
import { openLightbox } from '../state/lightbox.js'
import { navigate, query, route, routeClick } from '../state/router.js'
import { session } from '../state/session.js'

const slug = decodeURIComponent(route.path.match(/^\/exhibitions\/([^/]+)\/?$/)?.[1] || '')
const exhibition = ref(null)
const reviewToken = query('review')
const loading = ref(true)
const error = ref('')
const lightboxItems = computed(() => (exhibition.value?.items || []).map((item) => item.image || item.project.thumbnail_image).filter(Boolean))
onMounted(async () => {
  try {
    const suffix = reviewToken ? `?review=${encodeURIComponent(reviewToken)}` : ''
    const data = await api(`/api/exhibitions/${encodeURIComponent(slug)}${suffix}`, { cache: 'no-store' })
    exhibition.value = data.exhibition
    if (data.redirected) await navigate(`${exhibition.value.link_url}${suffix}`, { replace: true, bypassGuard: true })
    document.title = `${exhibition.value.title} — new origami.`
  }
  catch (caught) { error.value = caught.message }
  finally { loading.value = false }
})
function open(item) {
  const image = item.image || item.project.thumbnail_image
  const index = lightboxItems.value.findIndex((candidate) => candidate.id === image?.id && candidate.url === image?.url)
  if (image) openLightbox(lightboxItems.value, Math.max(index, 0), exhibition.value.title)
}
</script>
<template>
  <section class="exhibition-page">
    
    <template v-if="exhibition">
      <div class="page-tools"><a href="/exhibitions" @click="routeClick($event, '/exhibitions')">← exhibitions</a><a v-if="session.authenticated" class="html-button" :href="`/account/exhibitions?edit=${encodeURIComponent(exhibition.slug)}`" @click="routeClick($event, `/account/exhibitions?edit=${encodeURIComponent(exhibition.slug)}`)">edit</a></div>
      <header><h1>{{ exhibition.title }}</h1></header>
      <div v-if="exhibition.text" class="markdown-body exhibition-intro" v-html="renderMarkdown(exhibition.text)"></div>
      <div class="exhibition-sequence">
        <figure v-for="(item, index) in exhibition.items" :key="`${item.project.id}-${item.image?.id || index}`">
          <button type="button" class="thumbnail-button" @click="open(item)"><img :src="(item.image || item.project.thumbnail_image)?.url" :srcset="(item.image || item.project.thumbnail_image)?.srcset || undefined" :alt="(item.image || item.project.thumbnail_image)?.alt_text || item.project.title"></button>
          <figcaption>
            <strong>{{ (item.image || item.project.thumbnail_image)?.title || 'untitled' }}</strong>
            <i v-if="(item.image || item.project.thumbnail_image)?.date">{{ (item.image || item.project.thumbnail_image).date }}</i>
            <p v-if="(item.image || item.project.thumbnail_image)?.description">{{ (item.image || item.project.thumbnail_image).description }}</p>
            <a :href="item.project.link_url" @click="routeClick($event, item.project.link_url)">{{ item.project.title }}</a>
            <p v-if="item.caption">{{ item.caption }}</p>
          </figcaption>
        </figure>
      </div>
    </template>
    <p v-else class="field-error">{{ error || 'exhibition not found' }}</p>
  </section>
</template>
