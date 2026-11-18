<template>
  <div>
    <div class="page-heading">
      <div><h1>店铺设置</h1><p>管理店铺信息、营业时间和预约状态。</p></div>
      <ShopQR/>
    </div>
    <section v-loading="loading" class="atelier-panel settings-panel">
      <div class="panel-toolbar"><h2>店铺信息</h2><el-button type="text" :disabled="saving" @click="load">重新加载</el-button></div>
      <el-form label-position="top" @submit.native.prevent="save">
        <el-form-item label="店铺名称"><el-input v-model.trim="form.name" maxlength="30"/></el-form-item>
        <el-form-item label="店铺公告"><el-input v-model.trim="form.announcement" type="textarea" :rows="2" maxlength="240"/></el-form-item>
        <el-form-item label="自提地点"><el-input v-model.trim="form.location" maxlength="80"/></el-form-item>
        <el-form-item label="营业时间"><el-input v-model.trim="form.hours" maxlength="40"/></el-form-item>
        <el-form-item label="接受新预约"><el-switch v-model="form.open" active-text="接受预约" inactive-text="暂停预约"/></el-form-item>
        <el-button type="primary" native-type="submit" :loading="saving">保存店铺设置</el-button>
      </el-form>
    </section>
  </div>
</template>

<script>
import ShopQR from '@/components/ShopQR.vue'
import { loadCatalog, saveSettings } from '@/api/catalog'

export default {
  components: { ShopQR },
  data: () => ({
    form: { name: '', announcement: '', location: '', hours: '', quickCover: '', open: false, version: 0 },
    loading: true, saving: false,
  }),
  mounted() { this.load() },
  methods: {
    async load() {
      this.loading = true
      try {
        this.form = { quickCover: '', ...(await loadCatalog()).settings }
      } catch (error) { this.$message.error(error.message) }
      finally { this.loading = false }
    },
    async save() {
      if (this.saving || this.loading) return
      if (!this.form.name) { this.$message.warning('请填写店铺名称'); return }
      this.saving = true
      try {
        this.form = await saveSettings(this.form)
        this.$message.success('店铺设置已保存')
      } catch (error) { this.$message.error(error.message) }
      finally { this.saving = false }
    },
  },
}
</script>
