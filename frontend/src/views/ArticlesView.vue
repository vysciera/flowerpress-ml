<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { DEFAULT_IMAGE_URL } from '../lib/defaults.js'
import { api } from '../lib/api.js'
import { renderMarkdown } from '../lib/text.js'
import { openLightbox } from '../state/lightbox.js'
import { query, route, routeClick } from '../state/router.js'

const articles = ref([])
const loading = ref(true)
const error = ref('')
const page = computed(() => Number(query('page', '1')) || 1)
const pages = ref(1)
const total = ref(0)
const featured = ref([])
const featuredIntro = ref('')

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [data, settingsData] = await Promise.all([
      api(`/api/articles?page=${page.value}&limit=10`),
      api('/api/settings'),
    ])
    articles.value = data.projects || []
    pages.value = data.pages || 1
    total.value = Number(data.total) || articles.value.length
    featured.value = (settingsData.featured_articles || []).filter((article) => article.type === 'Article')
    featuredIntro.value = settingsData.settings?.article_intro || ''
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
}

watch(() => route.search, load)
onMounted(load)

function thumbnailURL(article) {
  return article.thumbnail_image?.poster_url || article.thumbnail_url || article.image_url || DEFAULT_IMAGE_URL
}
function summaryHTML(article) { return renderMarkdown(article.description || '') }
function openArticleThumbnail(article) {
  const item = article.thumbnail_image || {
    url: thumbnailURL(article), title: article.title || 'untitled', date: article.date_year || '', description: article.description || '', alt_text: article.title || 'Article image',
  }
  openLightbox([item], 0, article.title)
}
</script>

<template>
  <section class="articles-page projects-page">
    <header class="archive-index-header article-index-header">
      <div>
        <h1>articles/</h1>
        <p>writings, notes, essays, and other text published separately from the project archive.</p>
      </div>
      <div class="archive-index-meta">
        <span>{{ total }} {{ total === 1 ? 'article' : 'articles' }}</span>
      </div>
    </header>
    <section v-if="featuredIntro || featured.length" class="featured-archive article-showcase">
      <p v-if="featuredIntro" class="featured-intro">{{ featuredIntro }}</p>
      <div v-if="featured.length" class="featured-project-grid article-showcase-grid">
        <article v-for="article in featured" :key="`featured-article-${article.id}`">
          <button type="button" class="thumbnail-button" @click="openArticleThumbnail(article)"><img :src="thumbnailURL(article)" :alt="article.thumbnail_image?.alt_text || article.title"></button>
          <div><a :href="article.link_url" @click="routeClick($event, article.link_url)">{{ article.title }}</a><div v-if="article.description" class="project-description markdown-body" v-html="summaryHTML(article)"></div></div>
        </article>
      </div>
    </section>
    <template v-if="!loading">
      <FlashMessage :message="error" kind="error" />
      <section v-if="!error && articles.length" class="article-list" aria-label="Articles">
        <article v-for="article in articles" :key="article.id" class="article-index-item">
          <button class="thumbnail-button article-index-thumb" type="button" :aria-label="`Open ${article.title} image`" @click="openArticleThumbnail(article)">
            <img :src="thumbnailURL(article)" :srcset="article.thumbnail_image?.srcset || null" sizes="132px" :alt="article.thumbnail_image?.alt_text || article.title" :style="{ objectPosition: `${article.thumbnail_image?.focal_x || 50}% ${article.thumbnail_image?.focal_y || 50}%` }">
          </button>
          <div class="article-index-copy">
            <div class="article-heading"><a :href="article.link_url" @click="routeClick($event, article.link_url)"><u>{{ article.title }}</u></a><i v-if="article.date_year">{{ article.date_year }}</i></div>
            <div v-if="article.description" class="project-description markdown-body" v-html="summaryHTML(article)"></div>
            <a class="project-resource-link" :href="article.link_url" @click="routeClick($event, article.link_url)">{{ article.link_url }}</a>
          </div>
        </article>
      </section>
      <section v-else-if="!error" class="empty-state article-empty-state"><img :src="DEFAULT_IMAGE_URL" alt=""><h1>No articles yet</h1><p>Published writing will appear here.</p></section>
      <nav v-if="pages > 1" class="pagination" aria-label="Article pages">
        <a v-if="page > 1" :href="page === 2 ? '/articles' : `/articles?page=${page - 1}`" @click="routeClick($event, page === 2 ? '/articles' : `/articles?page=${page - 1}`)">← newer</a><span v-else></span>
        <a v-if="page < pages" :href="`/articles?page=${page + 1}`" @click="routeClick($event, `/articles?page=${page + 1}`)">older →</a>
      </nav>
    </template>
  </section>
</template>
