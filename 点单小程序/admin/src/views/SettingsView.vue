<template>
  <div>
    <div class="page-heading">
      <div>
        <h1>店铺设置</h1>
        <p>管理店铺信息、配送费、营业时间和预约状态。</p>
      </div>
      <ShopQR :shop-name="form.name" />
    </div>
    <div v-if="loadError" class="connection-alert" role="alert">
      <span>{{ loadError }}</span>
      <el-button size="mini" plain @click="load">立即重试</el-button>
    </div>
    <section v-loading="loading" class="atelier-panel settings-panel">
      <div class="panel-toolbar">
        <h2>店铺信息</h2>
        <el-button type="text" :disabled="saving" @click="load">重新加载</el-button>
      </div>
      <el-form label-position="top" :disabled="!!loadError" @submit.native.prevent="save">
        <el-form-item label="店铺名称" required><el-input v-model.trim="form.name" maxlength="30" /></el-form-item>
        <el-form-item label="店铺公告"
          ><el-input v-model.trim="form.announcement" type="textarea" :rows="2" maxlength="240"
        /></el-form-item>
        <div class="form-two">
          <el-form-item label="自提地点"><el-input v-model.trim="form.location" maxlength="80" /></el-form-item>
          <el-form-item label="营业时间"><el-input v-model.trim="form.hours" maxlength="40" /></el-form-item>
        </div>
        <div class="form-two">
          <el-form-item label="送货上门配送费（元）">
            <el-input v-model.trim="deliveryYuan" inputmode="decimal" placeholder="例如 2.00（填 0 免配送费）" />
            <p class="form-hint">范围 0 至 100 元，顾客选择送货上门时自动叠加。</p>
          </el-form-item>
          <el-form-item label="接受新预约"
            ><el-switch v-model="form.open" active-text="接受预约" inactive-text="暂停预约"
          /></el-form-item>
        </div>
        <el-button type="primary" native-type="submit" :loading="saving" :disabled="loading || !!loadError"
          >保存店铺设置</el-button
        >
      </el-form>
    </section>
  </div>
</template>

<script>
import ShopQR from '@/components/ShopQR.vue';
import { loadCatalog, saveSettings } from '@/api/catalog';
import { money, parseFeeYuan } from '@/utils/money';

export default {
  components: { ShopQR },
  data: () => ({
    form: { name: '', announcement: '', location: '', hours: '', quickCover: '', open: false, deliveryFee: 200, version: 0 },
    deliveryYuan: '2.00',
    loading: true,
    loadError: '',
    saving: false
  }),
  mounted() {
    this.load();
  },
  methods: {
    applySettings(settings) {
      this.form = { quickCover: '', deliveryFee: 200, ...settings };
      this.deliveryYuan = money(this.form.deliveryFee ?? 200);
    },
    async load() {
      this.loading = true;
      this.loadError = '';
      try {
        this.applySettings((await loadCatalog()).settings);
      } catch (error) {
        this.loadError = error.message || '店铺设置加载失败，请重试';
      } finally {
        this.loading = false;
      }
    },
    async save() {
      if (this.saving || this.loading || this.loadError) return;
      if (!this.form.name) {
        this.$message.warning('请填写店铺名称');
        return;
      }
      let deliveryFee;
      try {
        deliveryFee = parseFeeYuan(this.deliveryYuan);
      } catch (e) {
        this.$message.warning(e.message);
        return;
      }
      this.saving = true;
      try {
        this.applySettings(await saveSettings({ ...this.form, deliveryFee }));
        this.$message.success('店铺设置已保存');
      } catch (error) {
        this.$message.error(error.message);
        if (error.status === 409) await this.load();
      } finally {
        this.saving = false;
      }
    }
  }
};
</script>
