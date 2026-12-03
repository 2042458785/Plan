<template>
  <div>
    <div class="page-heading">
      <div>
        <h1>商品与库存</h1>
        <p>管理分类、商品资料与规格库存，支持列表快捷调库存。</p>
      </div>
      <div class="heading-actions">
        <el-button icon="el-icon-refresh" :loading="loading" @click="load">刷新</el-button>
        <el-button type="primary" icon="el-icon-plus" :disabled="!categories.length || loading" @click="edit()"
          >添加商品</el-button
        >
      </div>
    </div>

    <div v-if="loadError" class="connection-alert" role="alert">
      <span>{{ loadError }}</span>
      <el-button size="mini" plain @click="load">立即重试</el-button>
    </div>

    <section v-loading="loading" class="atelier-panel catalog-panel">
      <div class="panel-toolbar">
        <h2>商品分类</h2>
        <el-button icon="el-icon-plus" @click="editCategory()">新增分类</el-button>
      </div>
      <div v-if="categories.length" class="category-manager">
        <button class="category-filter" :aria-pressed="categoryId === null" @click="categoryId = null">
          全部商品（{{ products.length }}）
        </button>
        <div v-for="category in categories" :key="category.id" class="category-row">
          <button
            class="category-filter"
            :aria-pressed="categoryId === category.id"
            @click="categoryId = category.id"
          >
            {{ category.name }}（{{ categoryCounts[category.id] || 0 }}）
          </button>
          <el-button type="text" :disabled="categoryWorking" @click="editCategory(category)">改名</el-button>
          <el-button
            type="text"
            class="danger-text"
            :disabled="categoryWorking"
            @click="removeCategory(category)"
            >删除</el-button
          >
        </div>
      </div>
      <div v-else-if="!loading && !loadError" class="panel-empty">暂无分类。新增分类后即可添加商品。</div>
    </section>

    <section class="atelier-panel">
      <div class="panel-toolbar products-toolbar">
        <h2>
          {{ activeCategory ? activeCategory.name : '商品目录' }} <small>{{ filtered.length }} 件</small>
        </h2>
        <div class="products-filters">
          <el-radio-group v-model="stockFilter" size="mini" aria-label="按库存与状态筛选">
            <el-radio-button label="all">全部</el-radio-button>
            <el-radio-button label="on">在售</el-radio-button>
            <el-radio-button label="off">已下架</el-radio-button>
            <el-radio-button label="low">
              低库存<template v-if="lowStockCount"> ({{ lowStockCount }})</template>
            </el-radio-button>
          </el-radio-group>
          <el-input
            v-model="search"
            prefix-icon="el-icon-search"
            aria-label="搜索商品名称或分类"
            placeholder="搜索商品名称或分类"
            clearable
          />
        </div>
      </div>
      <div v-loading="loading">
        <ul v-if="filtered.length" class="inventory-list" aria-label="商品目录">
          <li v-for="product in filtered" :key="product.id" class="inventory-row">
            <div class="table-artwork">
              <img :src="product.image" :alt="product.name" loading="lazy" />
              <div>
                <strong>{{ product.name }}</strong
                ><span>{{ product.category }} · {{ (product.skus || []).length }} 个规格</span>
              </div>
            </div>
            <span class="inventory-price">¥ {{ money(product.price) }}</span>
            <span
              class="inventory-stock"
              :class="{ 'is-empty': product.stock === 0, 'is-low': product.stock > 0 && hasLowSku(product) }"
            >
              库存 {{ product.stock }}
              <em v-if="product.stock === 0" class="stock-pill stock-pill-empty">售罄</em>
              <em v-else-if="hasLowSku(product)" class="stock-pill stock-pill-low">低库存</em>
            </span>
            <el-tag size="small" :type="product.available ? 'success' : 'info'" effect="plain">
              {{ product.available ? '在售' : '已下架' }}
            </el-tag>
            <div class="inventory-actions">
              <el-button type="text" @click="openQuickStock(product)">改库存</el-button>
              <el-button type="text" @click="edit(product)">编辑</el-button>
              <el-button type="text" @click="duplicate(product)">复制</el-button>
              <el-button
                type="text"
                :loading="workingProduct === product.id"
                :disabled="!!workingProduct"
                @click="toggle(product)"
                >{{ product.available ? '下架' : '上架' }}</el-button
              >
              <el-button
                type="text"
                class="danger-text"
                :disabled="!!workingProduct"
                @click="removeProduct(product)"
                >删除</el-button
              >
            </div>
          </li>
        </ul>
        <div v-else-if="!loading" class="panel-empty">
          {{ search || stockFilter !== 'all' ? '没有匹配的商品' : '暂无商品' }}
        </div>
      </div>
    </section>

    <el-dialog
      :title="'快捷调整库存 · ' + (quickStockProduct ? quickStockProduct.name : '')"
      :visible.sync="quickStockDialog"
      width="460px"
      custom-class="category-editor"
      append-to-body
    >
      <div v-if="quickStockProduct" class="quick-stock-list">
        <div v-for="sku in quickStockSkus" :key="sku._key" class="quick-stock-row">
          <div class="quick-stock-label">
            <strong>{{ sku.variant }}</strong>
            <small>{{ sku.color }}</small>
          </div>
          <div class="quick-stock-controls">
            <el-button
              size="mini"
              icon="el-icon-minus"
              circle
              :disabled="quickStockSaving || sku.stock <= 0"
              @click="sku.stock = Math.max(0, Number(sku.stock || 0) - 1)"
            />
            <el-input-number
              v-model="sku.stock"
              :min="0"
              :max="100000"
              :controls="false"
              size="mini"
              class="quick-stock-input"
              :disabled="quickStockSaving"
            />
            <el-button
              size="mini"
              icon="el-icon-plus"
              circle
              :disabled="quickStockSaving || sku.stock >= 100000"
              @click="sku.stock = Math.min(100000, Number(sku.stock || 0) + 1)"
            />
          </div>
        </div>
      </div>
      <div slot="footer" class="dialog-actions">
        <el-button :disabled="quickStockSaving" @click="quickStockDialog = false">取消</el-button>
        <el-button type="primary" :loading="quickStockSaving" @click="saveQuickStock">保存库存</el-button>
      </div>
    </el-dialog>

    <el-dialog
      :title="categoryDraft.id ? '修改分类名称' : '新增分类'"
      :visible.sync="categoryDialog"
      width="420px"
      custom-class="category-editor"
      append-to-body
    >
      <el-form label-position="top" @submit.native.prevent="saveCategoryName">
        <el-form-item label="分类名称" for="category-name" required>
          <el-input
            id="category-name"
            v-model.trim="categoryDraft.name"
            maxlength="60"
            placeholder="例如：包包、项链"
          />
        </el-form-item>
        <div class="dialog-actions">
          <el-button @click="categoryDialog = false">取消</el-button>
          <el-button
            type="primary"
            native-type="submit"
            :loading="categoryWorking"
            :disabled="!categoryDraft.name"
            >保存分类</el-button
          >
        </div>
      </el-form>
    </el-dialog>

    <el-dialog
      :title="draft.id === 'new' ? '添加商品' : '编辑商品'"
      :visible.sync="dialog"
      width="720px"
      :close-on-click-modal="false"
      :close-on-press-escape="!saving"
      :show-close="!saving"
      :before-close="beforeCloseEditor"
      append-to-body
      custom-class="product-editor"
      @closed="clearPhotos"
    >
      <el-form id="product-editor-form" label-position="top" :disabled="saving" @submit.native.prevent="save">
        <el-form-item label="商品名称" required
          ><el-input v-model.trim="draft.name" maxlength="60"
        /></el-form-item>
        <fieldset class="editor-categories" :disabled="saving">
          <legend>分类 <span aria-hidden="true">*</span></legend>
          <label v-for="category in categories" :key="category.id">
            <input v-model="draft.categoryId" type="radio" name="product-category" :value="category.id" />
            <span>{{ category.name }}</span>
          </label>
        </fieldset>
        <div class="form-two">
          <el-form-item label="售价（元）" required
            ><el-input v-model.trim="draft.yuan" inputmode="decimal" placeholder="例如 29.90"
          /></el-form-item>
          <el-form-item label="上架状态"
            ><el-switch v-model="draft.available" active-text="在售" inactive-text="下架"
          /></el-form-item>
        </div>
        <section class="product-photos" aria-labelledby="product-photos-title">
          <h3 id="product-photos-title">商品相册</h3>
          <p class="form-hint">第一张作为商品列表封面。每组最多 8 张，单张不超过 4 MB。</p>
          <ProductPhotoGroup
            :key="editorSession"
            :photos="galleryPhotos"
            label="商品相册"
            primary-label="封面"
            :disabled="saving"
            @files="addPhotos(galleryPhotos, $event)"
            @link="addPhotoLink(galleryPhotos, $event)"
            @remove="removePhoto(galleryPhotos, $event)"
            @primary="makePrimary(galleryPhotos, $event)"
          />
        </section>
        <div class="sku-heading">
          <h3>规格与库存</h3>
          <el-button type="text" icon="el-icon-plus" @click="addSKU">添加规格</el-button>
        </div>
        <div class="editor-skus">
          <div v-for="(sku, index) in draft.skus" :key="sku._uid" class="editor-sku">
            <label
              >规格 / 戒围<input
                v-model.trim="sku.variant"
                :disabled="saving"
                class="el-input__inner"
                placeholder="标准款"
                maxlength="30"
            /></label>
            <label
              >颜色<input
                v-model.trim="sku.color"
                :disabled="saving"
                @focus="rememberColor(sku)"
                @change="renameColorPhotos(sku)"
                class="el-input__inner"
                placeholder="原色"
                maxlength="30"
            /></label>
            <label
              >库存<input
                v-model.trim="sku.stock"
                :disabled="saving"
                class="el-input__inner"
                name="sku-stock"
                inputmode="numeric"
                maxlength="6"
                placeholder="1"
            /></label>
            <el-button
              type="text"
              class="danger-text"
              :disabled="draft.skus.length <= 1"
              :aria-label="'移除规格 ' + (index + 1)"
              @click="draft.skus.splice(index, 1)"
              >移除</el-button
            >
          </div>
        </div>
        <p class="form-hint">每种规格和颜色单独计库存。</p>
        <section class="product-photos" aria-labelledby="color-photos-title">
          <h3 id="color-photos-title">按颜色配图</h3>
          <p class="form-hint">
            颜色来自上方规格。同色规格共用一组图，未配图时展示商品相册；没有相册时展示列表封面。
          </p>
          <details v-for="color in draftColors" :key="editorSession + ':' + color" class="color-photo-group">
            <summary>
              <strong>{{ color }}</strong
              ><span>{{ photosFor(color).length ? photosFor(color).length + ' 张' : '未配图' }}</span>
            </summary>
            <ProductPhotoGroup
              :photos="photosFor(color)"
              :label="color"
              :disabled="saving"
              @files="addPhotos(photosFor(color, true), $event)"
              @link="addPhotoLink(photosFor(color, true), $event)"
              @remove="removePhoto(photosFor(color), $event)"
              @primary="makePrimary(photosFor(color), $event)"
            />
          </details>
          <p v-if="!draftColors.length" class="form-hint">填写规格颜色后，即可为该颜色添加图片。</p>
        </section>
        <el-collapse class="optional-product-fields">
          <el-collapse-item title="描述、材质与其他资料（选填）" name="details">
            <el-form-item label="商品描述"
              ><el-input v-model.trim="draft.description" maxlength="120"
            /></el-form-item>
            <div class="form-two">
              <el-form-item label="英文名称"
                ><el-input v-model.trim="draft.english" maxlength="60"
              /></el-form-item>
              <el-form-item label="材质"
                ><el-input v-model.trim="draft.material" maxlength="100"
              /></el-form-item>
            </div>
            <el-form-item label="商品细节"
              ><el-input v-model="draft.details" type="textarea" :rows="3" maxlength="800"
            /></el-form-item>
            <el-form-item label="养护说明"
              ><el-input v-model="draft.care" type="textarea" :rows="3" maxlength="800"
            /></el-form-item>
          </el-collapse-item>
        </el-collapse>
      </el-form>
      <div slot="footer" class="dialog-actions product-editor-actions">
        <el-button :disabled="saving" @click="requestCloseEditor">取消</el-button>
        <el-button type="primary" native-type="submit" form="product-editor-form" :loading="saving">{{
          uploadProgress || '保存商品'
        }}</el-button>
      </div>
    </el-dialog>
  </div>
</template>

<script>
import {
  loadCatalog,
  saveProduct,
  deleteProduct,
  saveCategory,
  deleteCategory,
  uploadImage
} from '@/api/catalog';
import ProductPhotoGroup from '@/components/ProductPhotoGroup.vue';
import { money, parseYuan } from '@/utils/money';

let skuUidSeed = 1;
const withUid = sku => ({
  ...sku,
  _uid: sku._uid || skuUidSeed++,
  _prevColor: sku.color || ''
});

const fresh = () => ({
  id: 'new',
  name: '',
  english: '',
  description: '',
  categoryId: null,
  yuan: '',
  image: '',
  material: '',
  details: '',
  care: '',
  available: true,
  version: 0,
  skus: [withUid({ variant: '标准款', color: '原色', stock: 1 })]
});

const savedPhotos = urls => urls.map(url => ({ url, file: null }));

export default {
  components: { ProductPhotoGroup },
  data: () => ({
    products: [],
    categories: [],
    categoryId: null,
    stockFilter: 'all',
    search: '',
    loading: true,
    loadError: '',
    categoryDraft: { id: null, name: '' },
    categoryDialog: false,
    categoryWorking: false,
    draft: fresh(),
    initialSnapshot: '',
    dialog: false,
    saving: false,
    uploadProgress: '',
    workingProduct: '',
    galleryPhotos: [],
    colorPhotos: [],
    editorSession: 0,
    quickStockDialog: false,
    quickStockProduct: null,
    quickStockSkus: [],
    quickStockSaving: false
  }),
  computed: {
    draftColors() {
      return [...new Set(this.draft.skus.map(sku => sku.color.trim()).filter(Boolean))];
    },
    activeCategory() {
      return this.categories.find(category => category.id === this.categoryId);
    },
    categoryCounts() {
      const counts = {};
      for (const product of this.products) counts[product.categoryId] = (counts[product.categoryId] || 0) + 1;
      return counts;
    },
    lowStockCount() {
      return this.products.filter(p => p.available && this.hasLowSku(p)).length;
    },
    filtered() {
      const query = this.search.trim().toLowerCase();
      return this.products.filter(product => {
        if (this.categoryId && product.categoryId !== this.categoryId) return false;
        if (this.stockFilter === 'on' && !product.available) return false;
        if (this.stockFilter === 'off' && product.available) return false;
        if (this.stockFilter === 'low' && !(product.available && this.hasLowSku(product))) return false;
        return (product.name + product.category).toLowerCase().includes(query);
      });
    }
  },
  mounted() {
    if (this.$route.query && this.$route.query.filter === 'low') {
      this.stockFilter = 'low';
    }
    this.load();
  },
  beforeDestroy() {
    this.clearPhotos();
  },
  methods: {
    money,
    hasLowSku(product) {
      return (product.skus || []).some(sku => sku.stock <= 2) || product.stock <= 2;
    },
    editorSnapshot() {
      return JSON.stringify({
        draft: this.draft,
        gallery: this.galleryPhotos.map(p => p.url),
        colors: this.colorPhotos.map(g => [g.color, g.photos.map(p => p.url)])
      });
    },
    async load() {
      this.loading = true;
      this.loadError = '';
      try {
        const catalog = await loadCatalog();
        this.products = catalog.products;
        this.categories = catalog.categories;
        if (!this.activeCategory) this.categoryId = null;
      } catch (error) {
        this.loadError = error.message || '商品目录加载失败，请重试';
      } finally {
        this.loading = false;
      }
    },
    editCategory(category) {
      this.categoryDraft = category ? { ...category } : { id: null, name: '' };
      this.categoryDialog = true;
    },
    async saveCategoryName() {
      if (this.categoryWorking || !this.categoryDraft.name) return;
      this.categoryWorking = true;
      try {
        const category = await saveCategory(this.categoryDraft.id || 'new', {
          name: this.categoryDraft.name
        });
        this.categoryDialog = false;
        await this.load();
        this.categoryId = category.id;
        this.search = '';
        this.$message.success('分类已保存');
      } catch (error) {
        this.$message.error(error.message);
      } finally {
        this.categoryWorking = false;
      }
    },
    async removeCategory(category) {
      if (this.categoryWorking) return;
      try {
        await this.$confirm(
          `删除“${category.name}”会同时删除该分类下的全部商品（当前 ${
            this.categoryCounts[category.id] || 0
          } 件），此操作无法撤销。历史订单会保留。`,
          '删除分类及商品',
          { type: 'warning', confirmButtonText: '删除分类及商品', cancelButtonText: '取消' }
        );
      } catch {
        return;
      }
      this.categoryWorking = true;
      try {
        await deleteCategory(category.id);
        await this.load();
        this.$message.success('分类及商品已删除');
      } catch (error) {
        this.$message.error(error.message);
      } finally {
        this.categoryWorking = false;
      }
    },
    openQuickStock(product) {
      this.quickStockProduct = product;
      this.quickStockSkus = (product.skus || []).map((sku, idx) => ({
        ...sku,
        _key: sku.id || `${sku.variant}-${sku.color}-${idx}`
      }));
      this.quickStockDialog = true;
    },
    async saveQuickStock() {
      if (this.quickStockSaving || !this.quickStockProduct) return;
      const product = this.quickStockProduct;
      const skus = this.quickStockSkus.map(s => ({
        variant: s.variant,
        color: s.color,
        stock: Math.max(0, Math.min(100000, Math.floor(Number(s.stock) || 0)))
      }));
      this.quickStockSaving = true;
      try {
        const gallery = product.gallery && product.gallery.length ? product.gallery : null;
        await saveProduct(product.id, { ...product, gallery, skus });
        this.quickStockDialog = false;
        await this.load();
        this.$message.success('库存已更新');
      } catch (error) {
        this.$message.error(error.message);
        if (error.status === 409) {
          await this.load();
          const refreshed = this.products.find(p => p.id === product.id);
          if (refreshed) this.openQuickStock(refreshed);
        }
      } finally {
        this.quickStockSaving = false;
      }
    },
    edit(product) {
      this.clearPhotos();
      this.draft = product
        ? { ...product, yuan: money(product.price), skus: product.skus.map(sku => withUid(sku)) }
        : {
            ...fresh(),
            categoryId: this.categoryId || (this.categories.length === 1 ? this.categories[0].id : null)
          };
      this.editorSession += 1;
      if (product) {
        this.colorPhotos = Object.entries(product.colorImages || {}).map(([color, urls]) => ({
          color,
          photos: savedPhotos(urls)
        }));
        this.galleryPhotos = savedPhotos(
          product.gallery?.length
            ? product.gallery
            : product.image && !this.colorPhotos.some(group => group.photos.length)
            ? [product.image]
            : []
        );
      }
      this.initialSnapshot = this.editorSnapshot();
      this.dialog = true;
    },
    duplicate(product) {
      this.edit(product);
      this.draft.id = 'new';
      this.draft.version = 0;
      this.draft.name = `${product.name}（副本）`.slice(0, 60);
      this.initialSnapshot = '';
      this.$message.info('已复制商品信息，请确认名称与库存后保存');
    },
    beforeCloseEditor(done) {
      if (this.saving) return;
      if (this.initialSnapshot && this.editorSnapshot() === this.initialSnapshot) {
        done();
        return;
      }
      this.$confirm('有尚未保存的修改，确定关闭编辑窗口吗？', '放弃未保存的修改', {
        confirmButtonText: '放弃修改',
        cancelButtonText: '继续编辑',
        type: 'warning'
      })
        .then(() => done())
        .catch(() => {});
    },
    requestCloseEditor() {
      this.beforeCloseEditor(() => {
        this.dialog = false;
      });
    },
    addSKU() {
      const last = this.draft.skus[this.draft.skus.length - 1];
      this.draft.skus.push(withUid({ variant: '', color: last ? last.color : '', stock: 1 }));
    },
    photosFor(color, create = false) {
      const group = this.colorPhotos.find(item => item.color === color);
      if (group) return group.photos;
      const photos = [];
      if (create) this.colorPhotos.push({ color, photos });
      return photos;
    },
    rememberColor(sku) {
      if (sku.color && sku.color.trim()) sku._prevColor = sku.color.trim();
    },
    renameColorPhotos(sku) {
      const oldColor = sku._prevColor || '';
      const newColor = (sku.color || '').trim();
      if (!newColor || oldColor === newColor) return;
      sku._prevColor = newColor;
      if (!oldColor || this.draftColors.includes(oldColor) || this.photosFor(newColor).length) return;
      const group = this.colorPhotos.find(item => item.color === oldColor);
      if (!group) return;
      this.colorPhotos = this.colorPhotos.filter(item => item.color !== newColor);
      group.color = newColor;
    },
    flushColorRenames() {
      for (const sku of this.draft.skus) {
        this.renameColorPhotos(sku);
      }
    },
    addPhotos(photos, files) {
      const formats = ['image/jpeg', 'image/png', 'image/webp', 'image/gif'];
      if (
        files.some(
          file => !file.size || file.size > 4 * 1024 * 1024 || (file.type && !formats.includes(file.type))
        )
      ) {
        this.$message.warning('请选择不超过 4 MB 的 JPG、PNG、WebP 或 GIF 图片');
        return;
      }
      if (photos.length + files.length > 8) {
        this.$message.warning('每组最多 8 张图片，请减少选择数量');
        return;
      }
      photos.push(...files.map(file => ({ file, url: URL.createObjectURL(file) })));
    },
    addPhotoLink(photos, link) {
      if (
        !/^https:\/\/[^\s]+$/i.test(link) ||
        photos.some(photo => photo.url === link) ||
        photos.length >= 8
      ) {
        this.$message.warning('请输入有效且未添加的 HTTPS 图片地址');
        return;
      }
      photos.push({ url: link, file: null });
    },
    removePhoto(photos, index) {
      const [photo] = photos.splice(index, 1);
      if (photo.file) URL.revokeObjectURL(photo.url);
    },
    makePrimary(photos, index) {
      const [photo] = photos.splice(index, 1);
      photos.unshift(photo);
    },
    clearPhotos() {
      for (const photo of [...this.galleryPhotos, ...this.colorPhotos.flatMap(group => group.photos)]) {
        if (photo.file) URL.revokeObjectURL(photo.url);
      }
      this.galleryPhotos = [];
      this.colorPhotos = [];
      this.uploadProgress = '';
    },
    async uploadPhotos(photos, progress) {
      for (const photo of photos) {
        if (!photo.file) continue;
        progress.done += 1;
        this.uploadProgress = `正在上传图片 ${progress.done}/${progress.total}…`;
        const file = await this.optimizePhoto(photo.file);
        const { url } = await uploadImage(file);
        URL.revokeObjectURL(photo.url);
        photo.url = url;
        photo.file = null;
      }
      return photos.map(photo => photo.url);
    },
    async optimizePhoto(file) {
      // 保留 GIF 动图和 PNG/WebP 透明通道，仅对较大 JPEG 执行客户端缩放压缩
      if (file.type !== 'image/jpeg' || file.size < 300 * 1024 || !window.createImageBitmap) return file;
      let bitmap;
      try {
        bitmap = await window.createImageBitmap(file);
        const scale = Math.min(1, 1600 / Math.max(bitmap.width, bitmap.height));
        const canvas = document.createElement('canvas');
        canvas.width = Math.max(1, Math.round(bitmap.width * scale));
        canvas.height = Math.max(1, Math.round(bitmap.height * scale));
        const context = canvas.getContext('2d');
        if (!context) return file;
        context.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
        const blob = await new Promise(resolve => canvas.toBlob(resolve, 'image/jpeg', 0.84));
        if (!blob || blob.size >= file.size) return file;
        return new File([blob], file.name.replace(/\.[^.]+$/, '') + '.jpg', { type: 'image/jpeg' });
      } catch {
        return file;
      } finally {
        if (bitmap && bitmap.close) bitmap.close();
      }
    },
    async save() {
      if (this.saving) return;
      this.flushColorRenames();
      if (!this.draft.name || !this.draft.categoryId) {
        this.$message.warning('请填写商品名称并选择分类');
        return;
      }
      let price;
      try {
        price = parseYuan(this.draft.yuan);
      } catch (e) {
        this.$message.warning(e.message);
        return;
      }
      if (this.draft.skus.length > 120) {
        this.$message.warning('单件商品最多设置 120 个规格');
        return;
      }
      if (this.draft.skus.some(({ stock }) => !/^\d{1,6}$/.test(String(stock)) || Number(stock) > 100000)) {
        this.$message.warning('库存须为 0 至 100000 的整数');
        return;
      }
      if (!this.draft.skus.every(sku => sku.variant && sku.color)) {
        this.$message.warning('请填写每项规格和颜色');
        return;
      }
      const seenSku = new Set();
      for (const sku of this.draft.skus) {
        const key = `${sku.variant.toLowerCase()}\u0000${sku.color.toLowerCase()}`;
        if (seenSku.has(key)) {
          this.$message.warning(`存在重复的规格与颜色：${sku.variant} / ${sku.color}`);
          return;
        }
        seenSku.add(key);
      }
      const colorGroups = this.colorPhotos.filter(
        group => this.draftColors.includes(group.color) && group.photos.length
      );
      if (!this.galleryPhotos.length && !colorGroups.length) {
        this.$message.warning('请在商品相册或任一颜色添加图片');
        return;
      }
      const pendingUploads = [
        ...this.galleryPhotos.filter(p => p.file),
        ...colorGroups.flatMap(g => g.photos.filter(p => p.file))
      ].length;
      const progress = { done: 0, total: pendingUploads };
      this.saving = true;
      this.uploadProgress = pendingUploads ? `正在上传图片 0/${pendingUploads}…` : '正在保存…';
      try {
        const skus = this.draft.skus.map(sku => ({
          variant: sku.variant,
          color: sku.color,
          stock: Number(sku.stock)
        }));
        const gallery = await this.uploadPhotos(this.galleryPhotos, progress);
        const colorImages = Object.create(null);
        for (const group of colorGroups) {
          colorImages[group.color] = await this.uploadPhotos(group.photos, progress);
        }
        this.uploadProgress = '正在保存商品…';
        await saveProduct(this.draft.id, {
          ...this.draft,
          price,
          skus,
          image: gallery[0] || '',
          gallery,
          colorImages
        });
        this.initialSnapshot = '';
        this.dialog = false;
        await this.load();
        this.$message.success('商品已保存');
      } catch (error) {
        if (error.status === 409 && this.draft.id !== 'new') {
          await this.load();
          const latest = this.products.find(p => p.id === this.draft.id);
          if (latest) {
            this.draft.version = latest.version;
            this.$message.warning('刚刚有新订单更新了该商品库存，已同步最新版本号，请核对库存后再次点击保存');
          } else {
            this.$message.error(error.message);
          }
        } else {
          this.$message.error(this.saveErrorMessage(error));
          if (error.kind === 'timeout') await this.load();
        }
      } finally {
        this.saving = false;
        this.uploadProgress = '';
      }
    },
    saveErrorMessage(error) {
      if (error.stage === 'upload' && error.kind === 'timeout')
        return '图片上传超时，商品尚未保存。请检查网络或压缩图片后重试。';
      if (error.stage === 'upload' && error.kind === 'network')
        return '图片没有传到服务器，商品尚未保存。请检查网络后重试。';
      if (error.kind === 'timeout')
        return '保存超时，服务器可能已收到请求。正在刷新商品列表，请先确认保存结果再重试。';
      if (error.kind === 'network') return '网络连接失败，商品尚未保存。请恢复网络后重试。';
      return error.message;
    },
    async toggle(product) {
      if (this.workingProduct) return;
      this.workingProduct = product.id;
      try {
        const gallery = product.gallery && product.gallery.length ? product.gallery : null;
        await saveProduct(product.id, { ...product, gallery, available: !product.available });
        await this.load();
        this.$message.success(product.available ? '商品已下架' : '商品已上架');
      } catch (error) {
        this.$message.error(error.message);
        await this.load();
      } finally {
        this.workingProduct = '';
      }
    },
    async removeProduct(product) {
      if (this.workingProduct) return;
      try {
        await this.$confirm(
          `确定删除商品“${product.name}”吗？删除后顾客端将无法查看，历史订单记录会保留。`,
          '删除商品',
          { confirmButtonText: '确认删除', cancelButtonText: '取消', type: 'warning' }
        );
      } catch {
        return;
      }
      this.workingProduct = product.id;
      try {
        await deleteProduct(product.id);
        await this.load();
        this.$message.success('商品已删除');
      } catch (error) {
        this.$message.error(error.message);
      } finally {
        this.workingProduct = '';
      }
    }
  }
};
</script>
