<template>
  <span>
    <el-button plain icon="el-icon-picture-outline" @click="open">宣传海报</el-button>
    <el-dialog title="宣传海报" :visible.sync="visible" width="760px" append-to-body custom-class="shop-poster-dialog"
      @close="invalidate">
      <div class="shop-poster-layout">
        <el-form class="shop-poster-form" label-position="top" @submit.native.prevent="generate">
          <el-form-item label="顾客入口">
            <el-radio-group v-model="destination" aria-label="顾客入口" @change="generate">
              <el-radio-button label="store">完整商城</el-radio-button>
              <el-radio-button label="quick">快速小程序</el-radio-button>
            </el-radio-group>
          </el-form-item>
          <el-form-item label="扫码打开的网址" :error="urlError" for="shop-poster-url">
            <el-input id="shop-poster-url" v-model.trim="urls[destination]" placeholder="https://你的商城地址"
              autocomplete="off" inputmode="url" @input="invalidate"/>
          </el-form-item>
          <el-button native-type="submit" icon="el-icon-refresh" :loading="generating">生成宣传图</el-button>
          <p v-if="generationError" class="shop-poster-error" role="alert">{{ generationError }}</p>
          <div v-if="exports" class="shop-poster-downloads">
            <a :href="exports.poster" :download="'素序-' + destinationName + '-宣传图.png'" class="el-button el-button--primary">下载宣传图</a>
            <a :href="exports.qr" :download="'素序-' + destinationName + '-二维码.png'" class="el-button">下载二维码</a>
          </div>
        </el-form>
        <figure class="shop-poster-preview">
          <img v-if="exports" :src="exports.poster" :alt="'素序' + destinationName + '宣传图'" width="1080" height="1440">
          <p v-else class="shop-poster-placeholder" role="status">{{ generating ? '正在生成…' : '生成后可预览宣传图' }}</p>
        </figure>
      </div>
    </el-dialog>
  </span>
</template>

<script>
import { APP_CONFIG } from '@/config'
import { createShopPoster } from '@/utils/shopPoster'

export default {
  data: () => ({
    visible: false,
    destination: 'store',
    urls: { store: APP_CONFIG.storefrontURL, quick: APP_CONFIG.quickStorefrontURL },
    exports: null,
    generation: 0,
    generating: false,
    urlError: '',
    generationError: '',
  }),
  computed: {
    destinationName() {
      return this.destination === 'quick' ? '快速小程序' : '完整商城'
    },
  },
  methods: {
    open() {
      this.visible = true
      this.generate()
    },
    invalidate() {
      this.generation += 1
      this.generating = false
      this.exports = null
      this.urlError = ''
      this.generationError = ''
    },
    async generate() {
      this.invalidate()
      const generation = this.generation
      let url
      try {
        url = new URL(this.urls[this.destination])
        if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password) {
          throw new Error('Invalid URL')
        }
      } catch {
        this.urlError = '请输入完整的 HTTP 或 HTTPS 网址'
        return
      }

      this.generating = true
      try {
        const exports = await createShopPoster(url.href, this.destinationName)
        if (generation === this.generation) this.exports = exports
      } catch {
        if (generation === this.generation) this.generationError = '生成失败，请检查网址长度或重试'
      } finally {
        if (generation === this.generation) this.generating = false
      }
    },
  },
}
</script>
