import QRCode from 'qrcode';

const ink = '#27362d';
const paper = '#f7f1e5';
const serif = '"Songti SC", "Noto Serif CJK SC", "SimSun", serif';
const sans = '"PingFang SC", "Microsoft YaHei", sans-serif';
const quietZone = 4;

function loadPhoto(filename) {
  return new Promise((resolve, reject) => {
    const image = new Image();
    image.onload = () => resolve(image);
    image.onerror = () => reject(new Error('宣传图素材加载失败，请重试'));
    image.src = process.env.BASE_URL + 'images/' + filename;
  });
}

function paintPhoto(ctx, image, x, y, width, height) {
  const scale = Math.max(width / image.naturalWidth, height / image.naturalHeight);
  const sourceWidth = width / scale;
  const sourceHeight = height / scale;
  ctx.drawImage(
    image,
    (image.naturalWidth - sourceWidth) / 2,
    (image.naturalHeight - sourceHeight) / 2,
    sourceWidth,
    sourceHeight,
    x,
    y,
    width,
    height
  );
}

function renderQRCanvas(symbol, targetPixels) {
  const qrCanvas = document.createElement('canvas');
  const moduleCount = symbol.size + quietZone * 2;
  const scale = Math.max(1, Math.floor(targetPixels / moduleCount));
  const qrSize = moduleCount * scale;
  qrCanvas.width = qrSize;
  qrCanvas.height = qrSize;
  const qrContext = qrCanvas.getContext('2d');
  if (!qrContext) throw new Error('当前浏览器无法生成二维码');
  qrContext.fillStyle = '#fff';
  qrContext.fillRect(0, 0, qrSize, qrSize);
  qrContext.fillStyle = '#101811';
  for (let row = 0; row < symbol.size; row += 1) {
    for (let column = 0; column < symbol.size; column += 1) {
      if (symbol.get(row, column)) {
        qrContext.fillRect((column + quietZone) * scale, (row + quietZone) * scale, scale, scale);
      }
    }
  }
  return qrCanvas;
}

function canvasToObjectURL(canvas) {
  return new Promise(resolve => {
    if (canvas.toBlob) {
      canvas.toBlob(blob => {
        if (blob) resolve(URL.createObjectURL(blob));
        else resolve(canvas.toDataURL('image/png'));
      }, 'image/png');
    } else {
      resolve(canvas.toDataURL('image/png'));
    }
  });
}

export async function createShopPoster(address, destination, shopName = '') {
  const symbol = QRCode.create(address, { errorCorrectionLevel: 'M' }).modules;
  const canvas = document.createElement('canvas');
  canvas.width = 1080;
  canvas.height = 1440;
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error('当前浏览器无法生成宣传图');

  const [bag, jewelry] = await Promise.all([loadPhoto('bag.jpg'), loadPhoto('jewelry.jpg')]);
  const titleText = (shopName || '素序').split(/\s+/)[0] || '素序';
  ctx.fillStyle = paper;
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  ctx.textBaseline = 'middle';

  ctx.fillStyle = ink;
  ctx.font = '600 30px Georgia, serif';
  ctx.fillText('S U X U', 64, 88);
  ctx.font = '28px ' + sans;
  ctx.textAlign = 'right';
  ctx.fillText('布包 · 首饰 · 挂件', 1016, 88);
  ctx.textAlign = 'left';
  ctx.fillRect(64, 129, 952, 1);
  ctx.font = '500 102px ' + serif;
  ctx.fillText(titleText, 60, 220, 950);
  ctx.font = '32px ' + sans;
  ctx.fillText('将日常交给心动', 66, 310);

  paintPhoto(ctx, bag, 64, 368, 468, 492);
  paintPhoto(ctx, jewelry, 548, 368, 468, 492);

  ctx.fillStyle = ink;
  ctx.fillRect(0, 916, canvas.width, 524);
  ctx.fillStyle = '#f9f4e9';
  ctx.font = '30px ' + sans;
  ctx.fillText('扫码进入', 64, 1089);
  ctx.font = '600 66px ' + serif;
  ctx.fillText(destination, 61, 1178);
  ctx.font = '30px ' + sans;
  ctx.fillText('浏览商品 · 提交预约', 64, 1263);

  const posterQr = renderQRCanvas(symbol, 368);
  const hdQr = renderQRCanvas(symbol, 1024);

  ctx.fillStyle = '#fff';
  ctx.fillRect(632, 986, 384, 384);
  const qrInset = Math.floor((384 - posterQr.width) / 2);
  ctx.drawImage(posterQr, 632 + qrInset, 986 + qrInset);

  const [posterUrl, qrUrl] = await Promise.all([canvasToObjectURL(canvas), canvasToObjectURL(hdQr)]);
  return { posterUrl, qrUrl };
}
