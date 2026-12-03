import type { Product } from '@/types/catalog';

export function productImages(product: Product, color: string): string[] {
  const specific = product.colorImages?.[color];
  if (Array.isArray(specific) && specific.length) return specific;
  if (product.gallery?.length) return product.gallery;
  return product.image ? [product.image] : [];
}

/**
 * Ask the API for a compact derivative of stored media. External images and
 * bundled /images assets keep their original URL.
 */
export function mediaThumbnail(path: string): string {
  if (!path.startsWith('/api/v1/media/')) return path;
  return `${path}${path.includes('?') ? '&' : '?'}size=card`;
}
