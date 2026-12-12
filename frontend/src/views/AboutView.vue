<script setup>
import { onMounted, ref } from 'vue'
import { adaptImage, witness } from '../lib/flowerpress.js'
import { renderMarkdown } from '../lib/text.js'
import { openLightbox } from '../state/lightbox.js'
import { routeClick } from '../state/router.js'
import { session } from '../state/session.js'

const about = ref(null)
const loading = ref(true)
const error = ref('')
const displayURL = (url) => String(url || '').replace(/^mailto:/, '')

onMounted(async () => {
  try {
    const data = await witness.about()
    about.value = { ...data, contact_links: data.links || [], image_display_size: data.image_size || 'medium', image: adaptImage(data.image), image_url: data.image?.url || '' }
  } catch (caught) {
    error.value = caught.message
  } finally {
    loading.value = false
  }
})

function openAboutImage() {
  const image = about.value?.image || (about.value?.image_url ? {
    id: 'about', url: about.value.image_url, title: '', date: '', description: '', alt_text: 'About image', deep_link: '/about/#image-about',
  } : null)
  if (image) openLightbox([image], 0, image.alt_text || image.title || 'About')
}
</script>

<template>
  <section class="about-page">
    <template v-if="about">
      <div class="page-tools"><span></span><a v-if="session.authenticated" href="/account/about" @click="routeClick($event, '/account/about')">edit</a></div>
      <article class="about-copy">
        <h2>about/</h2>
        <button v-if="about.image?.url || about.image_url" id="image-about" class="thumbnail-button about-image about-image--lead" :class="`about-image--${about.image_display_size || 'large'}`" type="button" @click="openAboutImage">
          <img :src="about.image?.url || about.image_url" :srcset="about.image?.srcset || undefined" :alt="about.image?.alt_text || about.image?.title || 'About flowerpress'">
        </button>
        <div class="markdown-body" v-html="renderMarkdown(about.text, { references: about.references })"></div>
        <section v-if="about.contact_links?.length" class="contacts">
          <h2>contact</h2>
          <p v-for="link in about.contact_links" :key="link.label + link.url">
            → {{ link.label }}: <a :href="link.url" :target="link.new_tab ? '_blank' : null" :rel="link.new_tab ? 'noopener' : null">{{ displayURL(link.url) }}</a>
          </p>
        </section>
      </article>
    </template>
    <section v-else-if="!loading" class="empty-state"><span class="info-icon">i</span><h1>About unavailable</h1><p>{{ error }}</p></section>
  </section>
</template>
