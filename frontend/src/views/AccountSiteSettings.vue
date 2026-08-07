<script setup>
import { nextTick, onMounted, reactive, ref } from 'vue'
import FlashMessage from '../components/FlashMessage.vue'
import { api } from '../lib/api.js'
import { routeClick } from '../state/router.js'
const form = reactive({ site_title: 'new origami.', intro: '', featured_project_ids: [], featured_exhibition_id: 0, house_description: '', house_date: '' })
const projects = ref([])
const exhibitions = ref([])
const error = ref('')
const message = ref('')
async function load() { try { const data = await api('/api/account/settings/site'); Object.assign(form, data.settings || {}); projects.value = data.projects || []; exhibitions.value = data.exhibitions || [] } catch (caught) { error.value = caught.message } }
async function save() { error.value='';message.value='';try { const data=await api('/api/account/settings/site',{method:'PUT',body:JSON.stringify({...form,featured_project_ids:form.featured_project_ids.map(Number),featured_exhibition_id:Number(form.featured_exhibition_id)||0}),busy:true});Object.assign(form,data.settings);message.value=data.message } catch(caught){error.value=caught.message} }
onMounted(async () => { await load(); await nextTick(); if (window.location.hash) document.querySelector(window.location.hash)?.scrollIntoView({ block: 'start' }) })
</script>
<template>
<section class="account-workspace">
  <div class="page-tools"><a href="/account" @click="routeClick($event, '/account')">← account</a><a href="/projects" @click="routeClick($event, '/projects')">view archive</a></div>
  <header class="section-heading"><h1>featured archive/</h1></header>
  <FlashMessage :message="error" kind="error"/><FlashMessage :message="message"/>
  <form class="editor-panel" @submit.prevent="save">
    <header><span>01</span><div><h2>landing arrangement</h2><p>Select a restrained introduction and manually ordered featured resources.</p></div></header>
    <label>site title<input v-model="form.site_title" required></label>
    <label>introductory fragment<textarea v-model="form.intro" rows="6" placeholder="optional"></textarea></label>
    <label>featured projects<select v-model="form.featured_project_ids" multiple size="10"><option v-for="project in projects" :key="project.id" :value="project.id">{{ project.title }} · {{ project.status }}</option></select><small>Use the project order shown here; save order follows selection order where supported by the browser.</small></label>
    <label>featured exhibition<select v-model="form.featured_exhibition_id"><option :value="0">none</option><option v-for="exhibition in exhibitions" :key="exhibition.id" :value="exhibition.id">{{ exhibition.title }} · {{ exhibition.status }}</option></select></label>
    <section id="house-node" class="site-settings-subsection">
      <header><span>02</span><div><h2>house / flowerpress node</h2><p>Information shown when the central application node is opened in the house view.</p></div></header>
      <label>date<input v-model="form.house_date" placeholder="optional"></label>
      <label>description<textarea v-model="form.house_description" rows="6" maxlength="2000" placeholder="optional"></textarea></label>
    </section>
    <div class="editor-actions"><button type="submit">save site settings</button></div>
  </form>
</section>
</template>
