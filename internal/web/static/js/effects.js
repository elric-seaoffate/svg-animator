window.Effects = {
  buildPhotoElement(imgInfo, w, h, extraAttrs = '') {
    let imgSrc = '';
    if (imgInfo.b64) {
      imgSrc = imgInfo.b64.startsWith('data:')
        ? imgInfo.b64
        : `data:${imgInfo.mime || 'image/jpeg'};base64,${imgInfo.b64}`;
    } else {
      imgSrc = imgInfo.src || imgInfo.dataUrl || imgInfo.dataURL || imgInfo.data || '';
    }

    const fitMode = imgInfo.photoFit || 'match';
    const natW = imgInfo.naturalWidth || w;
    const natH = imgInfo.naturalHeight || h;

    const isCroppingThisBg = (typeof window !== 'undefined' && window.Stage && window.Stage.isCroppingBackground);
    const crop = imgInfo.crop;
    const hasCrop = !isCroppingThisBg && crop && crop.enabled !== false && (
      (crop.sourceWidth || crop.width) > 0 &&
      (crop.sourceHeight || crop.height) > 0
    );

    const safeImgSrc = String(imgSrc || '').replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
    if (hasCrop) {
      const sx = Math.max(0, crop.sourceX !== undefined ? crop.sourceX : (crop.x || 0));
      const sy = Math.max(0, crop.sourceY !== undefined ? crop.sourceY : (crop.y || 0));
      const sw = crop.sourceWidth !== undefined ? crop.sourceWidth : (crop.width || natW);
      const sh = crop.sourceHeight !== undefined ? crop.sourceHeight : (crop.height || natH);

      let par = 'xMidYMid meet';
      if (fitMode === 'cover') {
        par = 'xMidYMid slice';
      } else if (fitMode === 'stretch') {
        par = 'none';
      } else if (fitMode === 'contain' || fitMode === 'match') {
        par = 'xMidYMid meet';
      }

      return `<svg x="0" y="0" width="${w}" height="${h}" viewBox="${sx} ${sy} ${sw} ${sh}" preserveAspectRatio="${par}" ${extraAttrs} overflow="hidden"><image href="${safeImgSrc}" xlink:href="${safeImgSrc}" x="0" y="0" width="${natW}" height="${natH}" /></svg>`;
    }

    if (fitMode === 'contain') {
      return `<image href="${safeImgSrc}" xlink:href="${safeImgSrc}" x="0" y="0" width="${w}" height="${h}" preserveAspectRatio="xMidYMid meet" ${extraAttrs} />`;
    }
    if (fitMode === 'stretch') {
      return `<image href="${safeImgSrc}" xlink:href="${safeImgSrc}" x="0" y="0" width="${w}" height="${h}" preserveAspectRatio="none" ${extraAttrs} />`;
    }
    if (fitMode === 'cover') {
      const cropZoom = Math.max(1.0, (imgInfo.cropZoom || 100) / 100);
      const cropX = imgInfo.cropX !== undefined ? imgInfo.cropX : 50;
      const cropY = imgInfo.cropY !== undefined ? imgInfo.cropY : 50;

      const baseScale = Math.max(w / natW, h / natH) * cropZoom;
      const renderW = natW * baseScale;
      const renderH = natH * baseScale;
      const overflowX = Math.max(0, renderW - w);
      const overflowY = Math.max(0, renderH - h);
      const offsetX = -(overflowX * (cropX / 100));
      const offsetY = -(overflowY * (cropY / 100));

      return `<image href="${safeImgSrc}" xlink:href="${safeImgSrc}" x="${offsetX.toFixed(2)}" y="${offsetY.toFixed(2)}" width="${renderW.toFixed(2)}" height="${renderH.toFixed(2)}" preserveAspectRatio="none" ${extraAttrs} />`;
    }

    return `<image href="${safeImgSrc}" xlink:href="${safeImgSrc}" x="0" y="0" width="${w}" height="${h}" preserveAspectRatio="xMidYMid slice" ${extraAttrs} />`;
  },

  buildMiteredFrame(prefix, stopsBright1, stopsBright2, stopsDark1, stopsDark2, filletBrightCols, filletDarkCols, w, h, d, opts = {}) {
    const lightingOn = opts.frameLighting !== false;
    const lightDir = opts.frameLightDir || 'tl';
    const lightInt = (opts.frameLightInt !== undefined ? opts.frameLightInt : 70) / 100.0;
    const shadowOpacity = opts.frameShadow !== undefined ? opts.frameShadow : 0.55;
    const showFillet = opts.frameFillet !== false;

    const isFrontLight = !lightingOn || lightDir === 'front';

    const fD = d < 24 ? 2.5 : 4.5;
    const shD = Math.max(4, Math.round((d < 24 ? 8 : 16) * (0.4 + shadowOpacity * 0.9)));

    let topStops = stopsBright1;
    let leftStops = stopsBright2;
    let rightStops = stopsDark1;
    let bottomStops = stopsDark2;

    let fTopUrl = `url(#${prefix}FilletBright)`;
    let fLeftUrl = `url(#${prefix}FilletBright)`;
    let fRightUrl = `url(#${prefix}FilletDark)`;
    let fBotUrl = `url(#${prefix}FilletDark)`;

    if (isFrontLight) {
      topStops = stopsBright1;
      leftStops = stopsBright1;
      rightStops = stopsBright1;
      bottomStops = stopsBright1;
      fLeftUrl = fTopUrl;
      fRightUrl = fTopUrl;
      fBotUrl = fTopUrl;
    } else if (lightDir === 'tr') {
      topStops = stopsBright1;
      rightStops = stopsBright2;
      leftStops = stopsDark1;
      bottomStops = stopsDark2;
      fTopUrl = `url(#${prefix}FilletBright)`;
      fRightUrl = `url(#${prefix}FilletBright)`;
      fLeftUrl = `url(#${prefix}FilletDark)`;
      fBotUrl = `url(#${prefix}FilletDark)`;
    } else if (lightDir === 'bl') {
      bottomStops = stopsBright1;
      leftStops = stopsBright2;
      rightStops = stopsDark1;
      topStops = stopsDark2;
      fBotUrl = `url(#${prefix}FilletBright)`;
      fLeftUrl = `url(#${prefix}FilletBright)`;
      fRightUrl = `url(#${prefix}FilletDark)`;
      fTopUrl = `url(#${prefix}FilletDark)`;
    } else if (lightDir === 'br') {
      bottomStops = stopsBright1;
      rightStops = stopsBright2;
      leftStops = stopsDark1;
      topStops = stopsDark2;
      fBotUrl = `url(#${prefix}FilletBright)`;
      fRightUrl = `url(#${prefix}FilletBright)`;
      fLeftUrl = `url(#${prefix}FilletDark)`;
      fTopUrl = `url(#${prefix}FilletDark)`;
    }

    const renderStops = (arr) => arr.map(([off, col]) => `<stop offset="${off}%" stop-color="${col}" />`).join('');

    let defs = `
      <linearGradient id="${prefix}Top" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="0" y2="${d}">${renderStops(topStops)}</linearGradient>
      <linearGradient id="${prefix}Bottom" gradientUnits="userSpaceOnUse" x1="0" y1="${h}" x2="0" y2="${h - d}">${renderStops(bottomStops)}</linearGradient>
      <linearGradient id="${prefix}Left" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="${d}" y2="0">${renderStops(leftStops)}</linearGradient>
      <linearGradient id="${prefix}Right" gradientUnits="userSpaceOnUse" x1="${w}" y1="0" x2="${w - d}" y2="0">${renderStops(rightStops)}</linearGradient>
      <linearGradient id="${prefix}RebateTop" x1="0%" y1="0%" x2="0%" y2="100%">
        <stop offset="0%" stop-color="#000000" stop-opacity="${shadowOpacity}" />
        <stop offset="100%" stop-color="#000000" stop-opacity="0" />
      </linearGradient>
      <linearGradient id="${prefix}RebateBottom" x1="0%" y1="100%" x2="0%" y2="0%">
        <stop offset="0%" stop-color="#000000" stop-opacity="${shadowOpacity}" />
        <stop offset="100%" stop-color="#000000" stop-opacity="0" />
      </linearGradient>
      <linearGradient id="${prefix}RebateLeft" x1="0%" y1="0%" x2="100%" y2="0%">
        <stop offset="0%" stop-color="#000000" stop-opacity="${shadowOpacity}" />
        <stop offset="100%" stop-color="#000000" stop-opacity="0" />
      </linearGradient>
      <linearGradient id="${prefix}RebateRight" x1="100%" y1="0%" x2="0%" y2="0%">
        <stop offset="0%" stop-color="#000000" stop-opacity="${shadowOpacity}" />
        <stop offset="100%" stop-color="#000000" stop-opacity="0" />
      </linearGradient>
    `;

    let filletPolys = '';
    if (showFillet && filletBrightCols && filletDarkCols) {
      defs += `
        <linearGradient id="${prefix}FilletBright" x1="0%" y1="0%" x2="100%" y2="100%">
          <stop offset="0%" stop-color="${filletBrightCols[0]}" />
          <stop offset="100%" stop-color="${filletBrightCols[1]}" />
        </linearGradient>
        <linearGradient id="${prefix}FilletDark" x1="0%" y1="0%" x2="100%" y2="100%">
          <stop offset="0%" stop-color="${filletDarkCols[0]}" />
          <stop offset="100%" stop-color="${filletDarkCols[1]}" />
        </linearGradient>
      `;
      const fi = d - fD;
      filletPolys = `
        <polygon points="${fi},${fi} ${w - fi},${fi} ${w - d},${d} ${d},${d}" fill="${fTopUrl}" />
        <polygon points="${fi},${h - fi} ${w - fi},${h - fi} ${w - d},${h - d} ${d},${h - d}" fill="${fBotUrl}" />
        <polygon points="${fi},${fi} ${d},${d} ${d},${h - d} ${fi},${h - fi}" fill="${fLeftUrl}" />
        <polygon points="${w - fi},${fi} ${w - d},${d} ${w - d},${h - d} ${w - fi},${h - fi}" fill="${fRightUrl}" />
      `;
    }

    let lightingBevelOverlay = '';
    if (lightingOn) {
      if (lightDir === 'front') {
        const diff = ((lightInt - 0.5) * 0.36).toFixed(3);
        const uniformCol = lightInt >= 0.5
          ? `rgba(255,255,255,${diff})`
          : `rgba(0,0,0,${Math.abs(diff)})`;
        lightingBevelOverlay = `
          <polygon points="0,0 ${w},0 ${w - d},${d} ${d},${d}" fill="${uniformCol}" />
          <polygon points="0,${h} ${w},${h} ${w - d},${h - d} ${d},${h - d}" fill="${uniformCol}" />
          <polygon points="0,0 ${d},${d} ${d},${h - d} 0,${h}" fill="${uniformCol}" />
          <polygon points="${w},0 ${w - d},${d} ${w - d},${h - d} ${w},${h}" fill="${uniformCol}" />
        `;
      } else if (lightInt > 0) {
        const specOp = (lightInt * 0.24).toFixed(3);
        const shadeOp = (lightInt * 0.44).toFixed(3);
        const topCol = (lightDir === 'tl' || lightDir === 'tr') ? `rgba(255,255,255,${specOp})` : `rgba(0,0,0,${shadeOp})`;
        const botCol = (lightDir === 'bl' || lightDir === 'br') ? `rgba(255,255,255,${specOp})` : `rgba(0,0,0,${shadeOp})`;
        const leftCol = (lightDir === 'tl' || lightDir === 'bl') ? `rgba(255,255,255,${specOp})` : `rgba(0,0,0,${shadeOp})`;
        const rightCol = (lightDir === 'tr' || lightDir === 'br') ? `rgba(255,255,255,${specOp})` : `rgba(0,0,0,${shadeOp})`;

        lightingBevelOverlay = `
          <polygon points="0,0 ${w},0 ${w - d},${d} ${d},${d}" fill="${topCol}" />
          <polygon points="0,${h} ${w},${h} ${w - d},${h - d} ${d},${h - d}" fill="${botCol}" />
          <polygon points="0,0 ${d},${d} ${d},${h - d} 0,${h}" fill="${leftCol}" />
          <polygon points="${w},0 ${w - d},${d} ${w - d},${h - d} ${w},${h}" fill="${rightCol}" />
        `;
      }
    }

    let shadowRects = '';
    if (shadowOpacity > 0.01) {
      if (isFrontLight) {
        shadowRects = `
          <rect x="${d}" y="${d}" width="${w - 2 * d}" height="${shD}" fill="url(#${prefix}RebateTop)" />
          <rect x="${d}" y="${h - d - shD}" width="${w - 2 * d}" height="${shD}" fill="url(#${prefix}RebateBottom)" />
          <rect x="${d}" y="${d}" width="${shD}" height="${h - 2 * d}" fill="url(#${prefix}RebateLeft)" />
          <rect x="${w - d - shD}" y="${d}" width="${shD}" height="${h - 2 * d}" fill="url(#${prefix}RebateRight)" />
        `;
      } else {
        const castFromTop = lightDir === 'tl' || lightDir === 'tr';
        const castFromLeft = lightDir === 'tl' || lightDir === 'bl';

        if (castFromTop) {
          shadowRects += `<rect x="${d}" y="${d}" width="${w - 2 * d}" height="${shD}" fill="url(#${prefix}RebateTop)" />`;
        } else {
          shadowRects += `<rect x="${d}" y="${h - d - shD}" width="${w - 2 * d}" height="${shD}" fill="url(#${prefix}RebateBottom)" />`;
        }

        if (castFromLeft) {
          shadowRects += `<rect x="${d}" y="${d}" width="${shD}" height="${h - 2 * d}" fill="url(#${prefix}RebateLeft)" />`;
        } else {
          shadowRects += `<rect x="${w - d - shD}" y="${d}" width="${shD}" height="${h - 2 * d}" fill="url(#${prefix}RebateRight)" />`;
        }
      }
    }

    const overlay = `
      <g id="frameAssembly" pointer-events="none">
        <polygon points="0,0 ${w},0 ${w - d},${d} ${d},${d}" fill="url(#${prefix}Top)" />
        <polygon points="0,${h} ${w},${h} ${w - d},${h - d} ${d},${h - d}" fill="url(#${prefix}Bottom)" />
        <polygon points="0,0 ${d},${d} ${d},${h - d} 0,${h}" fill="url(#${prefix}Left)" />
        <polygon points="${w},0 ${w - d},${d} ${w - d},${h - d} ${w},${h}" fill="url(#${prefix}Right)" />
        ${lightingBevelOverlay}
        <line x1="0" y1="0" x2="${d}" y2="${d}" stroke="#000" stroke-opacity="0.55" stroke-width="1.2" />
        <line x1="${w}" y1="0" x2="${w - d}" y2="${d}" stroke="#000" stroke-opacity="0.55" stroke-width="1.2" />
        <line x1="0" y1="${h}" x2="${d}" y2="${h - d}" stroke="#000" stroke-opacity="0.6" stroke-width="1.2" />
        <line x1="${w}" y1="${h}" x2="${w - d}" y2="${h - d}" stroke="#000" stroke-opacity="0.6" stroke-width="1.2" />
        ${filletPolys}
        ${shadowRects}
        <rect x="${d}" y="${d}" width="${w - 2 * d}" height="${h - 2 * d}" fill="none" stroke="rgba(0,0,0,0.65)" stroke-width="1.2" />
      </g>
    `;

    return { defs, overlay };
  },

  buildFrameMarkup(overlaysCfg, w, h) {
    if (typeof window !== 'undefined' && window.EngineBridge && typeof window.EngineBridge.describeFrame === 'function') {
      const bridgeDesc = window.EngineBridge.describeFrame(overlaysCfg, w, h);
      if (bridgeDesc && (bridgeDesc.markup !== undefined || bridgeDesc.defs !== undefined)) {
        return { defs: bridgeDesc.defs || '', overlay: bridgeDesc.markup || '' };
      }
    }

    const style = overlaysCfg.frameStyle || 'walnut';
    const rawDepth = overlaysCfg.frameDepth || 44;
    const maxD = Math.min(w, h) / 2 - 12;
    const d = Math.max(10, Math.min(rawDepth, maxD));

    if (style === 'walnut') {
      return this.buildMiteredFrame(
        'walnut',
        [[0, '#5a3821'], [40, '#462a17'], [85, '#351e0e'], [100, '#281408']],
        [[0, '#52321c'], [40, '#402513'], [85, '#30190b'], [100, '#221106']],
        [[0, '#2b1509'], [40, '#210f05'], [85, '#180a03'], [100, '#100501']],
        [[0, '#251106'], [40, '#1c0b03'], [85, '#140702'], [100, '#0b0301']],
        ['#dfbe76', '#f5e1ad'],
        ['#805d1e', '#5c4010'],
        w, h, d, overlaysCfg
      );
    }

    if (style === 'mahogany') {
      return this.buildMiteredFrame(
        'mahog',
        [[0, '#6e1e14'], [35, '#54140c'], [80, '#3d0c06'], [100, '#290602']],
        [[0, '#631a10'], [35, '#4a110a'], [80, '#340904'], [100, '#210401']],
        [[0, '#380b06'], [40, '#290603'], [85, '#1c0301'], [100, '#120100']],
        [[0, '#300804'], [40, '#220402'], [85, '#160201'], [100, '#0d0100']],
        ['#e8c872', '#fff0b8'],
        ['#8c6718', '#5e430b'],
        w, h, d, overlaysCfg
      );
    }

    if (style === 'gold') {
      return this.buildMiteredFrame(
        'gold',
        [[0, '#fff1c2'], [25, '#e2b448'], [55, '#ffd56b'], [85, '#c5922e'], [100, '#a6761c']],
        [[0, '#f8e4a8'], [25, '#d4a539'], [55, '#f0c458'], [85, '#b68322'], [100, '#946513']],
        [[0, '#996815'], [35, '#734b07'], [70, '#8c5f11'], [100, '#553402']],
        [[0, '#8c5d10'], [35, '#664004'], [70, '#7d520c'], [100, '#4a2c01']],
        ['#fff8dc', '#ffe484'],
        ['#7a5409', '#4d3302'],
        w, h, d, overlaysCfg
      );
    }

    if (style === 'silver') {
      return this.buildMiteredFrame(
        'silver',
        [[0, '#f8fafc'], [25, '#cbd5e1'], [55, '#e2e8f0'], [85, '#94a3b8'], [100, '#64748b']],
        [[0, '#f1f5f9'], [25, '#cbd5e1'], [55, '#dce4ee'], [85, '#8696a8'], [100, '#475569']],
        [[0, '#64748b'], [40, '#475569'], [80, '#334155'], [100, '#1e293b']],
        [[0, '#475569'], [40, '#334155'], [80, '#1e293b'], [100, '#0f172a']],
        ['#ffffff', '#e2e8f0'],
        ['#475569', '#1e293b'],
        w, h, d, overlaysCfg
      );
    }

    if (style === 'matte') {
      return this.buildMiteredFrame(
        'matte',
        [[0, '#f8f6f0'], [90, '#f2efe6'], [100, '#e6e2d6']],
        [[0, '#f5f2eb'], [90, '#ede9df'], [100, '#ded9cc']],
        [[0, '#ebe7dd'], [90, '#e0dbd0'], [100, '#cfcac0']],
        [[0, '#e6e1d6'], [90, '#dad5c9'], [100, '#c7c1b4']],
        ['#ffffff', '#f5f3ed'],
        ['#c7c2b6', '#a8a295'],
        w, h, d, overlaysCfg
      );
    }

    if (style === 'obsidian') {
      return this.buildMiteredFrame(
        'obsidian',
        [[0, '#2c323c'], [35, '#1e232a'], [85, '#13171c'], [100, '#0a0d10']],
        [[0, '#262b34'], [35, '#1a1e24'], [85, '#101318'], [100, '#080a0d']],
        [[0, '#16191f'], [40, '#0f1216'], [85, '#090b0e'], [100, '#040507']],
        [[0, '#12151a'], [40, '#0b0d11'], [85, '#06080a'], [100, '#020304']],
        ['#58a6ff', '#1f6feb'],
        ['#161b22', '#0d1117'],
        w, h, d, overlaysCfg
      );
    }

    if (style === 'blueprint-border') {
      const outerPad = Math.max(8, Math.round(d * 0.35));
      const innerPad = d;
      const bw = w - innerPad * 2;
      const bh = h - innerPad * 2;
      const tbW = Math.min(280, Math.round(bw * 0.35));
      const tbH = Math.max(34, Math.min(54, Math.round(bh * 0.1)));
      const tbX = w - innerPad - tbW;
      const tbY = h - innerPad - tbH;
      const showTitleBlock = overlaysCfg.frameFillet !== false;

      let ticks = '';
      const cols = ['1', '2', '3', '4'];
      cols.forEach((lbl, idx) => {
        const cx = innerPad + (bw / 4) * (idx + 0.5);
        const tickX = innerPad + (bw / 4) * (idx + 1);
        if (idx < 3) {
          ticks += `<line x1="${tickX}" y1="${outerPad}" x2="${tickX}" y2="${innerPad}" stroke="#58a6ff" stroke-width="1" stroke-opacity="0.6" />`;
          ticks += `<line x1="${tickX}" y1="${h - innerPad}" x2="${tickX}" y2="${h - outerPad}" stroke="#58a6ff" stroke-width="1" stroke-opacity="0.6" />`;
        }
        ticks += `<text x="${cx}" y="${outerPad + (innerPad - outerPad) * 0.68}" fill="#58a6ff" font-family="monospace" font-size="${Math.max(9, Math.round((innerPad - outerPad) * 0.55))}" text-anchor="middle">${lbl}</text>`;
      });

      const rows = ['A', 'B', 'C', 'D'];
      rows.forEach((lbl, idx) => {
        const cy = innerPad + (bh / 4) * (idx + 0.5);
        const tickY = innerPad + (bh / 4) * (idx + 1);
        if (idx < 3) {
          ticks += `<line x1="${outerPad}" y1="${tickY}" x2="${innerPad}" y2="${tickY}" stroke="#58a6ff" stroke-width="1" stroke-opacity="0.6" />`;
          ticks += `<line x1="${w - innerPad}" y1="${tickY}" x2="${w - outerPad}" y2="${tickY}" stroke="#58a6ff" stroke-width="1" stroke-opacity="0.6" />`;
        }
        ticks += `<text x="${outerPad + (innerPad - outerPad) * 0.5}" y="${cy + 3}" fill="#58a6ff" font-family="monospace" font-size="${Math.max(9, Math.round((innerPad - outerPad) * 0.55))}" text-anchor="middle">${lbl}</text>`;
      });

      const titleBlockMarkup = showTitleBlock ? `
          <rect x="${tbX}" y="${tbY}" width="${tbW}" height="${tbH}" fill="#0b1320" fill-opacity="0.92" stroke="#58a6ff" stroke-width="1.5" />
          <line x1="${tbX}" y1="${tbY + tbH * 0.5}" x2="${tbX + tbW}" y2="${tbY + tbH * 0.5}" stroke="#58a6ff" stroke-width="1" stroke-opacity="0.6" />
          <line x1="${tbX + tbW * 0.62}" y1="${tbY + tbH * 0.5}" x2="${tbX + tbW * 0.62}" y2="${tbY + tbH}" stroke="#58a6ff" stroke-width="1" stroke-opacity="0.6" />
          <text x="${tbX + 8}" y="${tbY + tbH * 0.35}" fill="#e6edf3" font-family="monospace" font-size="${Math.max(9, Math.round(tbH * 0.24))}" font-weight="bold">SVG ANIMATOR STUDIO // SPEC</text>
          <text x="${tbX + 8}" y="${tbY + tbH * 0.82}" fill="#58a6ff" font-family="monospace" font-size="${Math.max(8, Math.round(tbH * 0.21))}">RES: ${w}x${h}</text>
          <text x="${tbX + tbW * 0.66}" y="${tbY + tbH * 0.82}" fill="#58a6ff" font-family="monospace" font-size="${Math.max(8, Math.round(tbH * 0.21))}">REV 1.2</text>
      ` : '';

      const overlay = `
        <g id="frameAssembly" pointer-events="none">
          <path d="M 0,0 L ${w},0 L ${w},${h} L 0,${h} Z M ${innerPad},${innerPad} L ${innerPad},${h - innerPad} L ${w - innerPad},${h - innerPad} L ${w - innerPad},${innerPad} Z" fill="#0b1320" fill-opacity="0.94" fill-rule="evenodd" />
          <rect x="${outerPad}" y="${outerPad}" width="${w - outerPad * 2}" height="${h - outerPad * 2}" fill="none" stroke="#58a6ff" stroke-width="1.5" stroke-opacity="0.85" />
          <rect x="${innerPad}" y="${innerPad}" width="${bw}" height="${bh}" fill="none" stroke="#58a6ff" stroke-width="2" />
          ${ticks}
          ${titleBlockMarkup}
        </g>
      `;
      return { defs: '', overlay };
    }

    if (style === 'cyber-hud') {
      const pad = d;
      const cornerLen = Math.min(85, Math.max(36, d * 1.8));
      const lightingOn = overlaysCfg.frameLighting !== false;
      const lightInt = (overlaysCfg.frameLightInt !== undefined ? overlaysCfg.frameLightInt : 70) / 100.0;
      const blurStd = lightingOn ? (1.0 + lightInt * 4.0).toFixed(1) : '0';

      const defs = `
        <filter id="hudGlow" x="-20%" y="-20%" width="140%" height="140%">
          <feGaussianBlur stdDeviation="${blurStd}" result="blur" />
          <feMerge><feMergeNode in="blur" /><feMergeNode in="SourceGraphic" /></feMerge>
        </filter>
      `;
      const overlay = `
        <g id="frameAssembly" pointer-events="none">
          <path d="M 0,0 L ${w},0 L ${w},${h} L 0,${h} Z M ${pad},${pad} L ${pad},${h - pad} L ${w - pad},${h - pad} L ${w - pad},${pad} Z" fill="#060a10" fill-opacity="0.9" fill-rule="evenodd" />
          <rect x="${pad}" y="${pad}" width="${w - pad * 2}" height="${h - pad * 2}" fill="none" stroke="#00ffcc" stroke-opacity="0.35" stroke-width="1.2" />
          <g stroke="#00ffcc" stroke-width="3" fill="none" ${lightingOn ? 'filter="url(#hudGlow)"' : ''}>
            <polyline points="${pad},${pad + cornerLen} ${pad},${pad} ${pad + cornerLen},${pad}" />
            <polyline points="${w - pad - cornerLen},${pad} ${w - pad},${pad} ${w - pad},${pad + cornerLen}" />
            <polyline points="${pad},${h - pad - cornerLen} ${pad},${h - pad} ${pad + cornerLen},${h - pad}" />
            <polyline points="${w - pad - cornerLen},${h - pad} ${w - pad},${h - pad} ${w - pad},${h - pad - cornerLen}" />
          </g>
          <line x1="${w / 2 - 45}" y1="${pad}" x2="${w / 2 + 45}" y2="${pad}" stroke="#00ffcc" stroke-width="3" />
          <line x1="${w / 2 - 45}" y1="${h - pad}" x2="${w / 2 + 45}" y2="${h - pad}" stroke="#00ffcc" stroke-width="3" />
          <text x="${pad + 8}" y="${Math.max(12, pad - 7)}" fill="#00ffcc" font-family="monospace" font-size="${Math.max(9, Math.min(13, Math.round(pad * 0.36)))}" letter-spacing="1.5">SYS.OPTICS // ONLINE</text>
          <text x="${w - pad - 8}" y="${Math.max(12, pad - 7)}" fill="#00ffcc" font-family="monospace" font-size="${Math.max(9, Math.min(13, Math.round(pad * 0.36)))}" text-anchor="end" letter-spacing="1.5">[${w}x${h}]</text>
        </g>
      `;
      return { defs, overlay };
    }

    if (style === 'mac-window') {
      const sideB = Math.max(8, Math.round(d * 0.3));
      const topBar = Math.max(30, Math.round(d * 0.95));
      const dotR = Math.max(4.5, Math.min(7.5, topBar * 0.18));
      const dotY = topBar / 2;
      const dotStart = sideB + dotR * 2.2;
      const dotGap = dotR * 3.1;

      const overlay = `
        <g id="frameAssembly" pointer-events="none">
          <path d="M 0,0 L ${w},0 L ${w},${h} L 0,${h} Z M ${sideB},${topBar} L ${sideB},${h - sideB} L ${w - sideB},${h - sideB} L ${w - sideB},${topBar} Z" fill="#161b22" fill-rule="evenodd" />
          <rect x="1" y="1" width="${w - 2}" height="${h - 2}" rx="10" fill="none" stroke="#30363d" stroke-width="2" />
          <line x1="${sideB}" y1="${topBar}" x2="${w - sideB}" y2="${topBar}" stroke="#30363d" stroke-width="1.5" />
          <circle cx="${dotStart}" cy="${dotY}" r="${dotR}" fill="#ff5f56" />
          <circle cx="${dotStart + dotGap}" cy="${dotY}" r="${dotR}" fill="#ffbd2e" />
          <circle cx="${dotStart + dotGap * 2}" cy="${dotY}" r="${dotR}" fill="#27c93f" />
          <text x="${w / 2}" y="${dotY + 4}" fill="#8b949e" font-family="-apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, monospace" font-size="${Math.max(10, Math.min(14, Math.round(topBar * 0.36)))}" font-weight="600" text-anchor="middle">svg-animator-studio — ${w}×${h}</text>
        </g>
      `;
      return { defs: '', overlay };
    }

    if (style === 'crt-vintage') {
      const rx = Math.max(18, Math.round(d * 0.65));
      const vigOp = overlaysCfg.frameShadow !== undefined ? overlaysCfg.frameShadow : 0.55;
      const showScanlines = overlaysCfg.frameFillet !== false;
      const defs = `
        <pattern id="crtScanlines" width="4" height="4" patternUnits="userSpaceOnUse">
          <line x1="0" y1="0" x2="4" y2="0" stroke="#000000" stroke-opacity="0.22" stroke-width="1.4" />
        </pattern>
        <radialGradient id="crtVignette" cx="50%" cy="50%" r="70%">
          <stop offset="60%" stop-color="#000000" stop-opacity="0" />
          <stop offset="100%" stop-color="#000000" stop-opacity="${vigOp}" />
        </radialGradient>
      `;
      const overlay = `
        <g id="frameAssembly" pointer-events="none">
          ${showScanlines ? `<rect x="${d}" y="${d}" width="${w - d * 2}" height="${h - d * 2}" fill="url(#crtScanlines)" />` : ''}
          <rect x="${d}" y="${d}" width="${w - d * 2}" height="${h - d * 2}" fill="url(#crtVignette)" />
          <path d="M 0,0 L ${w},0 L ${w},${h} L 0,${h} Z M ${d + rx},${d} L ${w - d - rx},${d} Q ${w - d},${d} ${w - d},${d + rx} L ${w - d},${h - d - rx} Q ${w - d},${h - d} ${w - d - rx},${h - d} L ${d + rx},${h - d} Q ${d},${h - d} ${d},${h - d - rx} L ${d},${d + rx} Q ${d},${d} ${d + rx},${d} Z" fill="#18191c" fill-rule="evenodd" />
          <rect x="${d}" y="${d}" width="${w - d * 2}" height="${h - d * 2}" rx="${rx}" fill="none" stroke="#0a0b0d" stroke-width="5" />
          <rect x="2" y="2" width="${w - 4}" height="${h - 4}" fill="none" stroke="#2d3139" stroke-width="4" />
          <circle cx="${w - d * 0.6}" cy="${h - d * 0.5}" r="4" fill="#2ea043" />
        </g>
      `;
      return { defs, overlay };
    }

    return { defs: '', overlay: '' };
  },

  build(state) {
    if (!state.image) return '';

    const w = state.image.width || 1280;
    const h = state.image.height || 720;
    const dur = state.duration || 7;
    const loop = state.loop || 'once';
    const rawCam = state.camera || {};
    const opt = state.optical || {};

    // Independent Camera Motion Duration & Playback Mode from the main Camera Rig panel
    const camDur = Number(rawCam.camDuration) > 0 ? Number(rawCam.camDuration) : dur;
    const camLoop = rawCam.camLoop || loop;
    const c = Object.assign({}, rawCam, {
      camDuration: camDur,
      camLoop: camLoop
    });
    const resolvedCam = this.prepareResolvedCameraConfig(c, w, h);

    const isBlank = !!state.image.isBlankCanvas;
    const clampToCanvas = resolvedCam.clampToCanvas !== false;

    const calcTransform = (zx, zy, zz, rollDeg = 0) => {
      return this.computeCameraTransformWithBounds(w, h, zx, zy, zz, rollDeg, clampToCanvas).transform;
    };

    const initCamState = this.evaluateCameraStateAtTime(resolvedCam, 0.0, w, h);
    const tStart = initCamState.transform || calcTransform(resolvedCam.startX, resolvedCam.startY, resolvedCam.startZoom, resolvedCam.startRoll || 0);
    const tEnd = calcTransform(resolvedCam.endX, resolvedCam.endY, resolvedCam.endZoom, resolvedCam.endRoll || 0);

    const hasCustomTimingOrShake = (Number(resolvedCam.startDelay) > 0) ||
      (Number(resolvedCam.holdStart) > 0) ||
      (Number(resolvedCam.holdEnd) > 0) ||
      (Number(resolvedCam.shakeIntensity) > 0) ||
      (Number(resolvedCam.startRoll) !== 0) ||
      (Number(resolvedCam.endRoll) !== 0) ||
      (resolvedCam.easing && resolvedCam.easing !== '' && resolvedCam.easing !== 'ease-in-out' && resolvedCam.easing !== 'cinematic');

    let cameraCSS = '';
    if (!resolvedCam.motion || resolvedCam.motion === 'static') {
      cameraCSS = `
        .camera-rig {
          transform-origin: 0px 0px;
          transform: ${tStart};
        }`;
    } else if (resolvedCam.motion === 'perspective-tilt' && String(resolvedCam.mode || 'static').toLowerCase() !== 'animated') {
      const pitch = resolvedCam.tiltX || 0;
      const yaw = resolvedCam.tiltY || 0;
      cameraCSS = `
        .camera-stage-3d {
          transform-origin: ${w / 2}px ${h / 2}px;
          transform: perspective(1000px) rotateX(${pitch}deg) rotateY(${yaw}deg);
        }
        .camera-rig {
          transform-origin: 0px 0px;
          transform: ${tStart};
        }`;
    } else if (resolvedCam.motion === 'ken-burns' && !hasCustomTimingOrShake) {
      let animTiming = `${camDur}s cubic-bezier(0.37, 0, 0.63, 1) 1 normal forwards`;
      if (camLoop === 'pingpong') {
        animTiming = `${camDur}s cubic-bezier(0.42, 0, 0.58, 1) infinite alternate`;
      } else if (camLoop === 'loop') {
        animTiming = `${camDur}s cubic-bezier(0.37, 0, 0.63, 1) infinite normal`;
      }
      cameraCSS = `
        @keyframes camKenBurns {
          0%   { transform: ${tStart}; }
          100% { transform: ${tEnd}; }
        }
        .camera-rig {
          transform-origin: 0px 0px;
          will-change: transform;
          animation: camKenBurns ${animTiming};
        }`;
    } else if (resolvedCam.motion === 'handheld-drift' && !(Number(resolvedCam.startDelay) > 0)) {
      const sway = resolvedCam.sway !== undefined ? resolvedCam.sway : 1.4;
      const breathe = (resolvedCam.breathe !== undefined ? resolvedCam.breathe : 1.8) / 100.0;
      const baseZoom = Math.max(1.06, resolvedCam.startZoom || 1.1);

      const k0 = calcTransform(resolvedCam.startX, resolvedCam.startY, baseZoom, 0.0);
      const k1 = calcTransform(resolvedCam.startX + sway * 0.50, resolvedCam.startY - sway * 0.35, baseZoom * (1.0 + breathe * 0.35), 0.18);
      const k2 = calcTransform(resolvedCam.startX + sway * 0.70, resolvedCam.startY + sway * 0.15, baseZoom * (1.0 + breathe * 0.75), -0.12);
      const k3 = calcTransform(resolvedCam.startX + sway * 0.25, resolvedCam.startY + sway * 0.55, baseZoom * (1.0 + breathe * 0.45), -0.28);
      const k4 = calcTransform(resolvedCam.startX - sway * 0.45, resolvedCam.startY + sway * 0.30, baseZoom * (1.0 + breathe * 0.90), 0.15);
      const k5 = calcTransform(resolvedCam.startX - sway * 0.65, resolvedCam.startY - sway * 0.25, baseZoom * (1.0 + breathe * 0.50), 0.25);
      const k6 = calcTransform(resolvedCam.startX - sway * 0.30, resolvedCam.startY - sway * 0.55, baseZoom * (1.0 + breathe * 0.20), -0.18);
      const k7 = calcTransform(resolvedCam.startX + sway * 0.20, resolvedCam.startY - sway * 0.25, baseZoom * (1.0 + breathe * 0.10), -0.08);

      const handIteration = camLoop === 'once'
        ? '1 normal forwards'
        : (camLoop === 'pingpong' ? 'infinite alternate' : 'infinite normal');
      cameraCSS = `
        @keyframes camHandheld {
          0%    { transform: ${k0}; animation-timing-function: ease-in-out; }
          12.5% { transform: ${k1}; animation-timing-function: ease-in-out; }
          25%   { transform: ${k2}; animation-timing-function: ease-in-out; }
          37.5% { transform: ${k3}; animation-timing-function: ease-in-out; }
          50%   { transform: ${k4}; animation-timing-function: ease-in-out; }
          62.5% { transform: ${k5}; animation-timing-function: ease-in-out; }
          75%   { transform: ${k6}; animation-timing-function: ease-in-out; }
          87.5% { transform: ${k7}; animation-timing-function: ease-in-out; }
          100%  { transform: ${k0}; }
        }
        .camera-rig {
          transform-origin: 0px 0px;
          will-change: transform;
          animation: camHandheld ${camDur}s linear ${handIteration};
        }`;
    } else {
      cameraCSS = this.buildSampledCameraCSS(resolvedCam, w, h, 32);
    }

    let filterDefs = `<clipPath id="viewportClip"><rect x="0" y="0" width="${w}" height="${h}" /></clipPath>`;
    let filterAttr = '';
    let extraOverlays = '';

    const bgColor = c.bgColor || '#0d1117';
    const bg = c.bgTransparent ? 'transparent' : bgColor;
    const patternType = state.image.pattern || 'blueprint';
    const gridColor = state.image.gridColor || '#1e293b';
    const gridSize = state.image.gridSize || 40;

    if (isBlank) {
      if (patternType === 'blueprint') {
        const major = gridSize * 4;
        filterDefs += `
          <pattern id="bgMinorGrid" width="${gridSize}" height="${gridSize}" patternUnits="userSpaceOnUse">
            <path d="M ${gridSize} 0 L 0 0 0 ${gridSize}" fill="none" stroke="${gridColor}" stroke-width="0.75" stroke-opacity="0.55" />
          </pattern>
          <pattern id="bgMajorGrid" width="${major}" height="${major}" patternUnits="userSpaceOnUse">
            <rect width="${major}" height="${major}" fill="url(#bgMinorGrid)" />
            <path d="M ${major} 0 L 0 0 0 ${major}" fill="none" stroke="${gridColor}" stroke-width="1.6" stroke-opacity="0.95" />
          </pattern>`;
      } else if (patternType === 'dots') {
        filterDefs += `
          <pattern id="bgDotGrid" width="${gridSize}" height="${gridSize}" patternUnits="userSpaceOnUse">
            <circle cx="${gridSize / 2}" cy="${gridSize / 2}" r="1.6" fill="${gridColor}" />
          </pattern>`;
      } else if (patternType === 'graph') {
        const sub = Math.max(8, Math.round(gridSize / 4));
        filterDefs += `
          <pattern id="bgGraphSub" width="${sub}" height="${sub}" patternUnits="userSpaceOnUse">
            <path d="M ${sub} 0 L 0 0 0 ${sub}" fill="none" stroke="${gridColor}" stroke-width="0.5" stroke-opacity="0.35" />
          </pattern>
          <pattern id="bgGraphGrid" width="${gridSize}" height="${gridSize}" patternUnits="userSpaceOnUse">
            <rect width="${gridSize}" height="${gridSize}" fill="url(#bgGraphSub)" />
            <path d="M ${gridSize} 0 L 0 0 0 ${gridSize}" fill="none" stroke="${gridColor}" stroke-width="1.1" stroke-opacity="0.8" />
          </pattern>`;
      } else if (patternType === 'dark-radial') {
        let bgStops = '';
        for (let k = 0; k <= 12; k++) {
          const t = k / 12;
          const q = t * t * t * (t * (t * 6 - 15) + 10);
          const col = this.lerpColorLinearSRGB(gridColor, bgColor, q);
          const op = (0.65 + 0.35 * q).toFixed(4);
          bgStops += `<stop offset="${(t * 100).toFixed(2)}%" stop-color="${col}" stop-opacity="${op}" />`;
        }
        filterDefs += `<radialGradient id="bgRadialGrad" cx="50%" cy="50%" r="75%">${bgStops}</radialGradient>`;
      }
    }

    const optType = String(opt.type || 'none');
    const rawOptMode = String(opt.mode || '').toLowerCase().trim();
    const coord = opt.coord || {};
    const hasOptCoord = Boolean(
      (coord.syncTiming && coord.syncTiming !== 'none') ||
      (coord.focalSpace && coord.focalSpace !== 'viewport') ||
      coord.velocityLink
    );
    const optMode = hasOptCoord
      ? 'animated'
      : ((rawOptMode === 'animated' || rawOptMode === 'static')
        ? rawOptMode
        : (optType === 'focus-pull' ? 'animated' : 'static'));
    const isAnimatedOpt = optMode === 'animated' && optType !== 'none';

    const initOptState = this.evaluateCoordinatedOpticalAtTime(opt, resolvedCam, initCamState, 0.0, w, h);
    const sampledOpt = isAnimatedOpt ? this.sampleOpticalCycle(opt, camDur, camLoop, w, h, 16, resolvedCam) : null;

    let mbOuterAttr = '';
    let mbInnerAttr = '';
    let mbOuterAnim = '';
    let mbInnerAnim = '';
    let vignetteOverlay = '';

    const uniqJoin = (arr) => arr.join(';');

    if (optType === 'focus-pull') {
      const regMode = String(opt.focusRegionMode || 'full-scene').toLowerCase().trim() || 'full-scene';
      let blurAnim = '';
      if (sampledOpt) {
        const blurVals = uniqJoin(sampledOpt.samples.map((s) => s.blur.toFixed(2)));
        blurAnim = `<animate attributeName="stdDeviation" values="${blurVals}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
      }
      if (regMode === 'radial-spot' || regMode === 'linear-band') {
        let maskAnim = '';
        if (sampledOpt) {
          const maskVals = uniqJoin(sampledOpt.samples.map((s) => s.maskDataUri));
          maskAnim = `<animate attributeName="href" values="${maskVals}" keyTimes="${sampledOpt.keyTimesStr}" calcMode="discrete" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
        }
        filterDefs += `<filter id="opt-focus" filterUnits="userSpaceOnUse" x="0" y="0" width="${w}" height="${h}" color-interpolation-filters="sRGB"><feGaussianBlur id="opt-focus-fe-blur" in="SourceGraphic" stdDeviation="${initOptState.blur.toFixed(2)}" result="blurred">${blurAnim}</feGaussianBlur><feImage id="opt-focus-fe-mask" href="${initOptState.maskDataUri}" x="0" y="0" width="${w}" height="${h}" preserveAspectRatio="none" result="blurMask">${maskAnim}</feImage><feComposite in="blurred" in2="blurMask" operator="in" result="blurPart"/><feComposite in="SourceGraphic" in2="blurMask" operator="out" result="sharpPart"/><feComposite in="sharpPart" in2="blurPart" operator="arithmetic" k1="0" k2="1" k3="1" k4="0"/></filter>`;
      } else {
        filterDefs += `<filter id="opt-focus" x="-8%" y="-8%" width="116%" height="116%"><feGaussianBlur id="opt-focus-fe-blur" stdDeviation="${initOptState.blur.toFixed(2)}">${blurAnim}</feGaussianBlur></filter>`;
      }
      filterAttr = (initOptState.filterBypass && !isAnimatedOpt) ? '' : `filter="url(#opt-focus)"`;

    } else if (optType === 'tilt-shift') {
      let blurAnim = '';
      let maskAnim = '';
      if (sampledOpt) {
        const blurVals = uniqJoin(sampledOpt.samples.map((s) => s.blur.toFixed(2)));
        const maskVals = uniqJoin(sampledOpt.samples.map((s) => s.maskDataUri));
        blurAnim = `<animate attributeName="stdDeviation" values="${blurVals}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
        maskAnim = `<animate attributeName="href" values="${maskVals}" keyTimes="${sampledOpt.keyTimesStr}" calcMode="discrete" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
      }
      filterDefs += `<filter id="opt-ts-blur" filterUnits="userSpaceOnUse" x="0" y="0" width="${w}" height="${h}" color-interpolation-filters="sRGB"><feGaussianBlur id="opt-ts-fe-blur" in="SourceGraphic" stdDeviation="${initOptState.blur.toFixed(2)}" result="blurred">${blurAnim}</feGaussianBlur><feImage id="opt-ts-fe-mask" href="${initOptState.maskDataUri}" x="0" y="0" width="${w}" height="${h}" preserveAspectRatio="none" result="blurMask">${maskAnim}</feImage><feComposite in="blurred" in2="blurMask" operator="in" result="blurPart"/><feComposite in="SourceGraphic" in2="blurMask" operator="out" result="sharpPart"/><feComposite in="sharpPart" in2="blurPart" operator="arithmetic" k1="0" k2="1" k3="1" k4="0"/></filter>`;
      filterAttr = (initOptState.filterBypass && !isAnimatedOpt) ? '' : `filter="url(#opt-ts-blur)"`;

    } else if (optType === 'motion-blur') {
      const maxInt = Math.max(Number(opt.mbInt) || 0, Number(opt.mbEndInt) || 0);
      const pad = Math.max(120, Math.round(maxInt * 3.5));
      let blurAnim = '';
      if (sampledOpt) {
        const blurVals = uniqJoin(sampledOpt.samples.map((s) => `${s.blur.toFixed(2)} 0`));
        blurAnim = `<animate attributeName="stdDeviation" values="${blurVals}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
        const cx = (w * 0.5).toFixed(2);
        const cy = (h * 0.5).toFixed(2);
        const outerRotVals = uniqJoin(sampledOpt.samples.map((s) => `${s.mbAngle.toFixed(2)} ${cx} ${cy}`));
        const innerRotVals = uniqJoin(sampledOpt.samples.map((s) => `${(-s.mbAngle).toFixed(2)} ${cx} ${cy}`));
        mbOuterAnim = `<animateTransform attributeName="transform" type="rotate" values="${outerRotVals}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
        mbInnerAnim = `<animateTransform attributeName="transform" type="rotate" values="${innerRotVals}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
      }
      filterDefs += `<filter id="opt-mb-blur" filterUnits="userSpaceOnUse" x="${-pad}" y="${-pad}" width="${w + pad * 2}" height="${h + pad * 2}"><feGaussianBlur id="opt-mb-fe-blur" stdDeviation="${initOptState.blur.toFixed(2)} 0">${blurAnim}</feGaussianBlur></filter>`;
      mbOuterAttr = `transform="${initOptState.mbOuterRotate}"`;
      mbInnerAttr = `transform="${initOptState.mbInnerRotate}"`;
      filterAttr = (initOptState.filterBypass && !isAnimatedOpt) ? '' : `filter="url(#opt-mb-blur)"`;

    } else if (optType === 'vignette') {
      const cx = ((initOptState.vigX / 100.0) * w).toFixed(2);
      const cy = ((initOptState.vigY / 100.0) * h).toFixed(2);
      const baseR = Math.max(10, Math.hypot(w, h) * 0.5).toFixed(2);
      let cxAnim = '';
      let cyAnim = '';
      if (sampledOpt) {
        cxAnim = `<animate attributeName="cx" values="${uniqJoin(sampledOpt.samples.map((s) => ((s.vigX / 100.0) * w).toFixed(2)))}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
        cyAnim = `<animate attributeName="cy" values="${uniqJoin(sampledOpt.samples.map((s) => ((s.vigY / 100.0) * h).toFixed(2)))}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
      }
      const vigStopsMarkup = this.buildVignetteStopsMarkup(initOptState, sampledOpt);
      filterDefs += `<radialGradient id="opt-vignette-grad" gradientUnits="userSpaceOnUse" cx="${cx}" cy="${cy}" r="${baseR}" gradientTransform="${initOptState.vigGradTransform}">${cxAnim}${cyAnim}${vigStopsMarkup}</radialGradient>`;
      const vigVis = (initOptState.filterBypass && !isAnimatedOpt) ? ' style="display:none;"' : '';
      vignetteOverlay = `<rect id="opt-vignette-overlay" x="0" y="0" width="${w}" height="${h}" fill="url(#opt-vignette-grad)" pointer-events="none"${vigVis} />`;

    } else if (optType === 'color-grade') {
      let satAnim = '';
      let rSlopeAnim = '';
      let gSlopeAnim = '';
      let bSlopeAnim = '';
      let icptAnim = '';
      if (sampledOpt) {
        satAnim = `<animate attributeName="values" values="${uniqJoin(sampledOpt.samples.map((s) => s.cgSaturation.toFixed(3)))}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
        rSlopeAnim = `<animate attributeName="slope" values="${uniqJoin(sampledOpt.samples.map((s) => s.cgSlopeR.toFixed(3)))}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
        gSlopeAnim = `<animate attributeName="slope" values="${uniqJoin(sampledOpt.samples.map((s) => s.cgSlopeG.toFixed(3)))}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
        bSlopeAnim = `<animate attributeName="slope" values="${uniqJoin(sampledOpt.samples.map((s) => s.cgSlopeB.toFixed(3)))}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
        icptAnim = `<animate attributeName="intercept" values="${uniqJoin(sampledOpt.samples.map((s) => s.cgIntercept.toFixed(3)))}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
      }
      filterDefs += `<filter id="opt-grade" x="0%" y="0%" width="100%" height="100%" color-interpolation-filters="sRGB"><feColorMatrix id="opt-cg-sat" in="SourceGraphic" type="saturate" values="${initOptState.cgSaturation.toFixed(3)}" result="sat">${satAnim}</feColorMatrix><feComponentTransfer id="opt-cg-transfer" in="sat"><feFuncR id="opt-cg-r" type="linear" slope="${initOptState.cgSlopeR.toFixed(3)}" intercept="${initOptState.cgIntercept.toFixed(3)}">${rSlopeAnim}${icptAnim}</feFuncR><feFuncG id="opt-cg-g" type="linear" slope="${initOptState.cgSlopeG.toFixed(3)}" intercept="${initOptState.cgIntercept.toFixed(3)}">${gSlopeAnim}${icptAnim}</feFuncG><feFuncB id="opt-cg-b" type="linear" slope="${initOptState.cgSlopeB.toFixed(3)}" intercept="${initOptState.cgIntercept.toFixed(3)}">${bSlopeAnim}${icptAnim}</feFuncB></feComponentTransfer></filter>`;
      filterAttr = (initOptState.filterBypass && !isAnimatedOpt) ? '' : `filter="url(#opt-grade)"`;

    } else if (optType === 'chromatic-aberration') {
      let rDxAnim = '';
      let rDyAnim = '';
      let bDxAnim = '';
      let bDyAnim = '';
      if (sampledOpt) {
        rDxAnim = `<animate attributeName="dx" values="${uniqJoin(sampledOpt.samples.map((s) => s.caDx.toFixed(2)))}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
        rDyAnim = `<animate attributeName="dy" values="${uniqJoin(sampledOpt.samples.map((s) => s.caDy.toFixed(2)))}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
        bDxAnim = `<animate attributeName="dx" values="${uniqJoin(sampledOpt.samples.map((s) => (-s.caDx).toFixed(2)))}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
        bDyAnim = `<animate attributeName="dy" values="${uniqJoin(sampledOpt.samples.map((s) => (-s.caDy).toFixed(2)))}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
      }
      filterDefs += `<filter id="opt-chroma" filterUnits="userSpaceOnUse" x="-64" y="-64" width="${w + 128}" height="${h + 128}" color-interpolation-filters="sRGB"><feColorMatrix in="SourceGraphic" type="matrix" values="0.80 0.25 0.15 0 0  0 0 0 0 0  0 0 0 0 0  0 0 0 1 0" result="r"/><feOffset id="opt-ca-r-off" in="r" dx="${initOptState.caDx.toFixed(2)}" dy="${initOptState.caDy.toFixed(2)}" result="ro">${rDxAnim}${rDyAnim}</feOffset><feColorMatrix in="SourceGraphic" type="matrix" values="0 0 0 0 0  0.12 0.82 0.12 0 0  0 0 0 0 0  0 0 0 1 0" result="g"/><feColorMatrix in="SourceGraphic" type="matrix" values="0 0 0 0 0  0 0 0 0 0  0.15 0.25 0.80 0 0  0 0 0 1 0" result="b"/><feOffset id="opt-ca-b-off" in="b" dx="${(-initOptState.caDx).toFixed(2)}" dy="${(-initOptState.caDy).toFixed(2)}" result="bo">${bDxAnim}${bDyAnim}</feOffset><feBlend mode="screen" in="ro" in2="g" result="rg"/><feBlend mode="screen" in="rg" in2="bo"/></filter>`;
      filterAttr = (initOptState.filterBypass && !isAnimatedOpt) ? '' : `filter="url(#opt-chroma)"`;

    } else if (optType === 'bloom') {
      let matAnim = '';
      let blurAnim = '';
      if (sampledOpt) {
        matAnim = `<animate attributeName="values" values="${uniqJoin(sampledOpt.samples.map((s) => s.bloomMatrix))}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
        blurAnim = `<animate attributeName="stdDeviation" values="${uniqJoin(sampledOpt.samples.map((s) => s.bloomRadius.toFixed(2)))}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
      }
      filterDefs += `<filter id="opt-bloom" x="-5%" y="-5%" width="110%" height="110%" color-interpolation-filters="sRGB"><feColorMatrix id="opt-bloom-thresh" in="SourceGraphic" type="matrix" values="${initOptState.bloomMatrix}" result="hi">${matAnim}</feColorMatrix><feGaussianBlur id="opt-bloom-blur" in="hi" stdDeviation="${initOptState.bloomRadius.toFixed(2)}" result="glow">${blurAnim}</feGaussianBlur><feBlend mode="screen" in="SourceGraphic" in2="glow"/></filter>`;
      filterAttr = (initOptState.filterBypass && !isAnimatedOpt) ? '' : `filter="url(#opt-bloom)"`;
    }

    let baseSurfaceMarkup = '';
    if (isBlank) {
      let baseRects = c.bgTransparent ? '' : `<rect x="0" y="0" width="${w}" height="${h}" fill="${bgColor}" />`;
      if (patternType === 'blueprint') {
        baseRects += `<rect x="0" y="0" width="${w}" height="${h}" fill="url(#bgMajorGrid)" />`;
      } else if (patternType === 'dots') {
        baseRects += `<rect x="0" y="0" width="${w}" height="${h}" fill="url(#bgDotGrid)" />`;
      } else if (patternType === 'graph') {
        baseRects += `<rect x="0" y="0" width="${w}" height="${h}" fill="url(#bgGraphGrid)" />`;
      } else if (patternType === 'dark-radial') {
        baseRects += `<rect x="0" y="0" width="${w}" height="${h}" fill="url(#bgRadialGrad)" />`;
      }
      baseSurfaceMarkup = baseRects;
    } else {
      const bgRectIfContain = (state.image.photoFit === 'contain' && !c.bgTransparent)
        ? `<rect x="0" y="0" width="${w}" height="${h}" fill="${bgColor}" />`
        : '';
      baseSurfaceMarkup = `${bgRectIfContain}${this.buildPhotoElement(state.image, w, h)}`;
    }

    let frameOverlay = '';
    if (state.overlays && state.overlays.frame) {
      const fResult = this.buildFrameMarkup(state.overlays, w, h);
      filterDefs += fResult.defs;
      frameOverlay = fResult.overlay;
    }

    const escJsonAttr = (obj) => JSON.stringify(obj || {})
      .replace(/&/g, '&amp;')
      .replace(/'/g, '&#39;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;');
    const camDataAttr = `data-sva-camera-config='${escJsonAttr(resolvedCam)}' data-canvas-w="${w}" data-canvas-h="${h}"`;
    const optDataAttr = optType !== 'none'
      ? `data-sva-optical-config='${escJsonAttr(opt)}' data-cam-duration="${camDur}" data-cam-loop="${camLoop}" data-canvas-w="${w}" data-canvas-h="${h}"`
      : '';

    return `
    <svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 ${w} ${h}" width="${w}" height="${h}" preserveAspectRatio="xMidYMid meet" shape-rendering="geometricPrecision" text-rendering="geometricPrecision" style="background-color: ${bg}; width: 100%; height: 100%;">
        <defs>
            ${filterDefs}
            <style>
              ${cameraCSS}
            </style>
        </defs>
        
        <!-- INNER CAMERA LENS -->
        <g clip-path="url(#viewportClip)">
          <g id="cameraStage3D" class="camera-stage-3d">
            <g class="camera-rig" ${camDataAttr}>
              <g id="opt-mb-outer" ${mbOuterAttr}>
                ${mbOuterAnim}
                <g id="opt-filter-root" ${filterAttr} ${optDataAttr}>
                  <g id="opt-mb-inner" ${mbInnerAttr}>
                    ${mbInnerAnim}
                    <g id="scene-world">
                      <g id="scene-background">
                        ${baseSurfaceMarkup}
                      </g>
                      ${extraOverlays}
                      <!-- INJECT_CAMERA_RIG_ELEMENTS -->
                    </g>
                  </g>
                </g>
              </g>
            </g>
          </g>
          ${vignetteOverlay}
          <g id="scene-hud-layer"><!-- INJECT_HUD_ELEMENTS --></g>
        </g>

        ${frameOverlay}
    </svg>
    `;
  },

  solveBezier(x1, y1, x2, y2, x) {
    if (x <= 0) return 0;
    if (x >= 1) return 1;
    if (x1 === y1 && x2 === y2) return x;
    let t = x;
    for (let i = 0; i < 8; i++) {
      const cx = 3 * x1;
      const bx = 3 * (x2 - x1) - cx;
      const ax = 1 - cx - bx;
      const currX = ((ax * t + bx) * t + cx) * t - x;
      if (Math.abs(currX) < 1e-6) break;
      const dx = (3 * ax * t + 2 * bx) * t + cx;
      if (Math.abs(dx) < 1e-6) break;
      t -= currX / dx;
    }
    t = Math.max(0, Math.min(1, t));
    const cy = 3 * y1;
    const by = 3 * (y2 - y1) - cy;
    const ay = 1 - cy - by;
    return ((ay * t + by) * t + cy) * t;
  },

  evaluateOpticalEasing(easing, p) {
    if (p <= 0) return 0;
    if (p >= 1) return 1;
    const e = String(easing || 'ease-in-out').toLowerCase().trim();
    if (e === 'linear') return p;
    if (e === 'cinematic' || e === 'cinematic-smooth') return this.solveBezier(0.22, 1.0, 0.36, 1.0, p);
    if (e === 'ease-out') return this.solveBezier(0.25, 1.0, 0.5, 1.0, p);
    if (e === 'ease-in') return this.solveBezier(0.42, 0.0, 1.0, 1.0, p);
    if (e === 'whip') return this.solveBezier(0.75, 0.0, 0.25, 1.0, p);
    return this.solveBezier(0.42, 0.0, 0.58, 1.0, p);
  },

  lerpAngleShortest(degA, degB, u) {
    const a = Number(degA) || 0;
    const b = Number(degB) || 0;
    const rad = (b - a) * (Math.PI / 180.0);
    const delta = Math.atan2(Math.sin(rad), Math.cos(rad)) * (180.0 / Math.PI);
    return a + delta * u;
  },

  lerpColorLinearSRGB(hexA, hexB, u) {
    const parseHex = (str) => {
      let s = String(str || '#000000').trim().replace(/^#/, '');
      if (s.length === 3) s = s[0] + s[0] + s[1] + s[1] + s[2] + s[2];
      if (s.length !== 6) return [0, 0, 0];
      const r = parseInt(s.slice(0, 2), 16);
      const g = parseInt(s.slice(2, 4), 16);
      const b = parseInt(s.slice(4, 6), 16);
      if (isNaN(r) || isNaN(g) || isNaN(b)) return [0, 0, 0];
      return [r / 255.0, g / 255.0, b / 255.0];
    };
    const ca = String(hexA || '#000000');
    const cb = String(hexB || ca);
    if (u <= 0) return ca;
    if (u >= 1) return cb;
    const [r1, g1, b1] = parseHex(ca);
    const [r2, g2, b2] = parseHex(cb);
    const lr = Math.pow(r1, 2.2) * (1 - u) + Math.pow(r2, 2.2) * u;
    const lg = Math.pow(g1, 2.2) * (1 - u) + Math.pow(g2, 2.2) * u;
    const lb = Math.pow(b1, 2.2) * (1 - u) + Math.pow(b2, 2.2) * u;
    const toHex = (v) => Math.round(Math.pow(Math.max(0, Math.min(1, v)), 1 / 2.2) * 255).toString(16).padStart(2, '0');
    return '#' + toHex(lr) + toHex(lg) + toHex(lb);
  },

  buildVignetteStopsMarkup(initOptState, sampledOpt = null) {
    const N = 15; // 16 stops total: k=0..14 from inner..outer, k=15 at 100%
    const inner0 = Number(initOptState.vigInnerOffset) || 0;
    const outer0 = Number(initOptState.vigOuterOffset) || 100;
    const int0 = Number(initOptState.vigIntensity) || 0;
    const col0 = initOptState.vigColor || '#000000';
    let out = '';
    for (let k = 0; k <= N; k++) {
      const isEdge = k === N;
      const t = isEdge ? 1.0 : (k / (N - 1));
      const curve = isEdge ? 1.0 : (t * t * t * (t * (t * 6.0 - 15.0) + 10.0));
      const pct0 = isEdge ? 100.0 : (inner0 + (outer0 - inner0) * t);
      const op0 = int0 * curve;
      let idAttr = '';
      if (k === 0) idAttr = ' id="opt-vig-stop-inner"';
      else if (k === N - 1) idAttr = ' id="opt-vig-stop-outer"';
      else if (k === N) idAttr = ' id="opt-vig-stop-edge"';
      let anims = '';
      if (sampledOpt && Array.isArray(sampledOpt.samples) && sampledOpt.samples.length > 0) {
        const colVals = sampledOpt.samples.map((s) => s.vigColor || '#000000').join(';');
        const colAnim = `<animate attributeName="stop-color" values="${colVals}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
        if (isEdge) {
          const opVals = sampledOpt.samples.map((s) => (Number(s.vigIntensity) || 0).toFixed(4)).join(';');
          const opAnim = `<animate attributeName="stop-opacity" values="${opVals}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
          anims = `${opAnim}${colAnim}`;
        } else {
          const offVals = sampledOpt.samples.map((s) => {
            const inn = Number(s.vigInnerOffset) || 0;
            const outr = Number(s.vigOuterOffset) || 100;
            return ((inn + (outr - inn) * t) / 100.0).toFixed(4);
          }).join(';');
          const opVals = sampledOpt.samples.map((s) => ((Number(s.vigIntensity) || 0) * curve).toFixed(4)).join(';');
          const offAnim = `<animate attributeName="offset" values="${offVals}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
          const opAnim = (k === 0) ? '' : `<animate attributeName="stop-opacity" values="${opVals}" keyTimes="${sampledOpt.keyTimesStr}" ${sampledOpt.beginAttr} ${sampledOpt.durAttr} ${sampledOpt.repeatAttr} />`;
          anims = `${offAnim}${opAnim}${colAnim}`;
        }
      }
      out += `<stop${idAttr} data-vig-stop="${k}" offset="${pct0.toFixed(2)}%" stop-color="${col0}" stop-opacity="${op0.toFixed(4)}">${anims}</stop>`;
    }
    return out;
  },

  buildRegionalMaskDataURI(w, h, shape, posX, posY, widthPct, featherPct, angleDeg) {
    const cw = Number(w) > 0 ? Number(w) : 1280;
    const ch = Number(h) > 0 ? Number(h) : 720;
    const wp = Number(widthPct) > 0 ? Number(widthPct) : 20;
    const fp = Number(featherPct) > 0 ? Number(featherPct) : 15;
    const cx = ((Number(posX) || 0) / 100.0) * cw;
    const cy = ((Number(posY) || 0) / 100.0) * ch;
    const halfW = wp / 2.0;
    const cleanShape = String(shape || 'horizontal').toLowerCase().trim();
    let svg = '';
    if (cleanShape === 'radial' || cleanShape === 'radial-spot') {
      const r = Math.max(10, Math.max(cw, ch) * 0.75);
      const s1 = Math.max(0, Math.min(98, halfW));
      const s2 = Math.max(s1 + 1.0, Math.min(100, halfW + fp));
      svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${Math.round(cw)} ${Math.round(ch)}" width="${Math.round(cw)}" height="${Math.round(ch)}"><defs><radialGradient id="g" gradientUnits="userSpaceOnUse" cx="${cx.toFixed(2)}" cy="${cy.toFixed(2)}" r="${r.toFixed(2)}"><stop offset="0%" stop-color="white" stop-opacity="0"/><stop offset="${s1.toFixed(2)}%" stop-color="white" stop-opacity="0"/><stop offset="${s2.toFixed(2)}%" stop-color="white" stop-opacity="1"/><stop offset="100%" stop-color="white" stop-opacity="1"/></radialGradient></defs><rect width="${Math.round(cw)}" height="${Math.round(ch)}" fill="url(#g)"/></svg>`;
    } else {
      let effAngle = Number(angleDeg) || 0;
      if (cleanShape === 'vertical' && Math.abs(effAngle) < 1e-4) effAngle = 90.0;
      const span = Math.max(100, Math.hypot(cw, ch) * 1.15);
      const s1 = Math.max(0, Math.min(100, 50.0 - halfW - fp));
      const s2 = Math.max(s1, Math.min(100, 50.0 - halfW));
      const s3 = Math.max(s2, Math.min(100, 50.0 + halfW));
      const s4 = Math.max(s3, Math.min(100, 50.0 + halfW + fp));
      svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${Math.round(cw)} ${Math.round(ch)}" width="${Math.round(cw)}" height="${Math.round(ch)}"><defs><linearGradient id="g" gradientUnits="userSpaceOnUse" x1="${cx.toFixed(2)}" y1="${(cy - span * 0.5).toFixed(2)}" x2="${cx.toFixed(2)}" y2="${(cy + span * 0.5).toFixed(2)}" gradientTransform="rotate(${effAngle.toFixed(2)}, ${cx.toFixed(2)}, ${cy.toFixed(2)})"><stop offset="0%" stop-color="white" stop-opacity="1"/><stop offset="${s1.toFixed(2)}%" stop-color="white" stop-opacity="1"/><stop offset="${s2.toFixed(2)}%" stop-color="white" stop-opacity="0"/><stop offset="${s3.toFixed(2)}%" stop-color="white" stop-opacity="0"/><stop offset="${s4.toFixed(2)}%" stop-color="white" stop-opacity="1"/><stop offset="100%" stop-color="white" stop-opacity="1"/></linearGradient></defs><rect width="${Math.round(cw)}" height="${Math.round(ch)}" fill="url(#g)"/></svg>`;
    }
    const b64 = (typeof btoa === 'function')
      ? btoa(svg)
      : (typeof Buffer !== 'undefined' ? Buffer.from(svg, 'utf8').toString('base64') : '');
    return 'data:image/svg+xml;base64,' + b64;
  },

  evaluateOpticalAtTime(opt, timeSec, camDur, camLoop, canvasW, canvasH) {
    if (!opt || !opt.type || opt.type === 'none') {
      return { type: 'none', mode: 'static', isActive: false, active: false, filterBypass: true, filterAttr: '', blur: 0 };
    }
    const w = Number(canvasW) > 0 ? Number(canvasW) : 1280;
    const h = Number(canvasH) > 0 ? Number(canvasH) : 720;
    const rawMode = String(opt.mode || '').toLowerCase().trim();
    const mode = (rawMode === 'animated' || rawMode === 'static')
      ? rawMode
      : (opt.type === 'focus-pull' ? 'animated' : 'static');
    const delay = Math.max(0, Number(opt.startDelay) || 0);
    const dur = Math.max(0.1, Number(opt.focusDur) > 0 ? Number(opt.focusDur) : (Number(camDur) > 0 ? Number(camDur) : 4.0));
    const h0 = Math.max(0, Number(opt.holdStart) || 0);
    const h1 = Math.max(0, Number(opt.holdEnd) || 0);
    let loopMode = String(opt.optLoop || '').toLowerCase().trim();
    if (!loopMode || loopMode === 'inherit-camera') {
      loopMode = String(camLoop || 'once').toLowerCase().trim() || 'once';
    }
    const easing = opt.easing || 'ease-in-out';

    let u = 0;
    let rawP = 0;
    if (mode === 'animated' && timeSec >= delay) {
      const elapsed = timeSec - delay;
      if (loopMode === 'pingpong') {
        if (h0 === 0 && h1 === 0) {
          const totalCycle = dur * 2.0;
          const rem = (elapsed % totalCycle) / dur;
          if (rem <= 1.0) {
            rawP = Math.max(0, Math.min(1, rem));
            u = this.evaluateOpticalEasing(easing, rawP);
          } else {
            const rev = Math.max(0, Math.min(1, rem - 1.0));
            rawP = 1.0 - rev;
            u = 1.0 - this.evaluateOpticalEasing(easing, rev);
          }
        } else {
          const totalCycle = h0 + dur + h1 + dur;
          const rem = elapsed % totalCycle;
          if (rem <= h0) {
            u = 0; rawP = 0;
          } else if (rem < h0 + dur) {
            rawP = (rem - h0) / dur;
            u = this.evaluateOpticalEasing(easing, rawP);
          } else if (rem <= h0 + dur + h1) {
            u = 1; rawP = 1;
          } else {
            const rev = (rem - (h0 + dur + h1)) / dur;
            rawP = Math.max(0, Math.min(1, 1.0 - rev));
            u = 1.0 - this.evaluateOpticalEasing(easing, rev);
          }
        }
      } else if (loopMode === 'loop') {
        const passSpan = h0 + dur + h1;
        const rem = elapsed % passSpan;
        if (rem <= h0) { u = 0; rawP = 0; }
        else if (rem < h0 + dur) { rawP = (rem - h0) / dur; u = this.evaluateOpticalEasing(easing, rawP); }
        else { u = 1; rawP = 1; }
      } else {
        if (elapsed <= h0) { u = 0; rawP = 0; }
        else if (elapsed < h0 + dur) { rawP = (elapsed - h0) / dur; u = this.evaluateOpticalEasing(easing, rawP); }
        else { u = 1; rawP = 1; }
      }
    }

    const evalEnv = (rp, ratio) => {
      if (rp <= 0 || rp >= 1) return 0;
      let r = Number(ratio) > 0 ? Number(ratio) : 0.35;
      r = Math.max(0.05, Math.min(0.49, r));
      if (rp < r) return this.evaluateOpticalEasing(easing, rp / r);
      if (rp <= 1.0 - r) return 1.0;
      return 1.0 - this.evaluateOpticalEasing(easing, (rp - (1.0 - r)) / r);
    };

    const evalStops = (stops) => {
      const s0 = stops[0];
      if (stops.length === 1 || timeSec < delay) {
        return { blur: Number(s0.blur) || 0, posX: Number(s0.posX) || 50, posY: Number(s0.posY) || 50, width: Number(s0.width) || 20, feather: Number(s0.feather) || 15, angle: Number(s0.angle) || 0, progress: 0 };
      }
      const elapsed = timeSec - delay;
      const sh0 = Math.max(0, Number(s0.holdDur) || 0);
      let totalForward = sh0;
      for (let i = 1; i < stops.length; i++) {
        const td = Number(stops[i].travelDur) > 0 ? Number(stops[i].travelDur) : 1.0;
        totalForward += td + Math.max(0, Number(stops[i].holdDur) || 0);
      }
      let localSec = elapsed;
      if (loopMode === 'pingpong') {
        const cyc = totalForward * 2.0;
        const rem = elapsed % cyc;
        localSec = rem <= totalForward ? rem : (cyc - rem);
      } else if (loopMode === 'loop') {
        localSec = elapsed % totalForward;
      } else if (elapsed >= totalForward) {
        const last = stops[stops.length - 1];
        return { blur: Number(last.blur) || 0, posX: Number(last.posX) || 50, posY: Number(last.posY) || 50, width: Number(last.width) || 20, feather: Number(last.feather) || 15, angle: Number(last.angle) || 0, progress: 1 };
      }
      if (localSec <= sh0) {
        return { blur: Number(s0.blur) || 0, posX: Number(s0.posX) || 50, posY: Number(s0.posY) || 50, width: Number(s0.width) || 20, feather: Number(s0.feather) || 15, angle: Number(s0.angle) || 0, progress: 0 };
      }
      let cursor = sh0;
      for (let i = 1; i < stops.length; i++) {
        const prev = stops[i - 1];
        const curr = stops[i];
        const td = Number(curr.travelDur) > 0 ? Number(curr.travelDur) : 1.0;
        const hd = Math.max(0, Number(curr.holdDur) || 0);
        if (localSec < cursor + td) {
          const segP = (localSec - cursor) / td;
          const su = this.evaluateOpticalEasing(curr.easing || easing, segP);
          return {
            blur: (Number(prev.blur) || 0) + ((Number(curr.blur) || 0) - (Number(prev.blur) || 0)) * su,
            posX: (Number(prev.posX) || 50) + ((Number(curr.posX) || 50) - (Number(prev.posX) || 50)) * su,
            posY: (Number(prev.posY) || 50) + ((Number(curr.posY) || 50) - (Number(prev.posY) || 50)) * su,
            width: (Number(prev.width) || 20) + ((Number(curr.width) || 20) - (Number(prev.width) || 20)) * su,
            feather: (Number(prev.feather) || 15) + ((Number(curr.feather) || 15) - (Number(prev.feather) || 15)) * su,
            angle: this.lerpAngleShortest(prev.angle || 0, curr.angle || 0, su),
            progress: localSec / totalForward
          };
        }
        cursor += td;
        if (localSec <= cursor + hd) {
          return { blur: Number(curr.blur) || 0, posX: Number(curr.posX) || 50, posY: Number(curr.posY) || 50, width: Number(curr.width) || 20, feather: Number(curr.feather) || 15, angle: Number(curr.angle) || 0, progress: localSec / totalForward };
        }
        cursor += hd;
      }
      const last = stops[stops.length - 1];
      return { blur: Number(last.blur) || 0, posX: Number(last.posX) || 50, posY: Number(last.posY) || 50, width: Number(last.width) || 20, feather: Number(last.feather) || 15, angle: Number(last.angle) || 0, progress: 1 };
    };

    const st = {
      type: opt.type,
      mode: mode,
      isActive: true,
      active: true,
      progress: Number(u.toFixed(4)),
      rawProgress: Number(rawP.toFixed(4)),
      filterBypass: false,
      filterAttr: ''
    };

    if (opt.type === 'focus-pull') {
      const regMode = String(opt.focusRegionMode || 'full-scene').toLowerCase().trim() || 'full-scene';
      st.regionMode = regMode;
      let curBlur, posX, posY, rad, feather, ang;
      if (mode === 'animated' && Array.isArray(opt.stops) && opt.stops.length >= 2) {
        const r = evalStops(opt.stops);
        curBlur = r.blur; posX = r.posX; posY = r.posY; rad = r.width; feather = r.feather; ang = r.angle; st.progress = Number(r.progress.toFixed(4));
      } else {
        const sb = Number(opt.startBlur) || 0;
        const eb = mode === 'static' ? sb : (Number(opt.endBlur) || 0);
        curBlur = sb + (eb - sb) * u;
        const sx = opt.focusPosX !== undefined ? Number(opt.focusPosX) : 50;
        const sy = opt.focusPosY !== undefined ? Number(opt.focusPosY) : 50;
        const sr = Number(opt.focusRadius) > 0 ? Number(opt.focusRadius) : 30;
        const sf = Number(opt.focusFeather) > 0 ? Number(opt.focusFeather) : 18;
        const sa = Number(opt.focusAngle) || 0;
        const ex = opt.focusEndPosX !== undefined ? Number(opt.focusEndPosX) : sx;
        const ey = opt.focusEndPosY !== undefined ? Number(opt.focusEndPosY) : sy;
        const er = Number(opt.focusEndRadius) > 0 ? Number(opt.focusEndRadius) : sr;
        const ef = Number(opt.focusEndFeather) > 0 ? Number(opt.focusEndFeather) : sf;
        const ea = opt.focusEndAngle !== undefined ? Number(opt.focusEndAngle) : sa;
        posX = sx + (ex - sx) * u;
        posY = sy + (ey - sy) * u;
        rad = sr + (er - sr) * u;
        feather = sf + (ef - sf) * u;
        ang = this.lerpAngleShortest(sa, ea, u);
      }
      st.blur = Number(Math.max(0, curBlur).toFixed(2));
      st.posX = Number(posX.toFixed(2));
      st.posY = Number(posY.toFixed(2));
      st.width = Number(rad.toFixed(2));
      st.feather = Number(feather.toFixed(2));
      st.angle = Number(ang.toFixed(2));
      st.filterBypass = st.blur < 0.05;
      st.filterAttr = st.filterBypass ? '' : 'filter="url(#opt-focus)"';
      if (regMode === 'radial-spot' || regMode === 'linear-band') {
        st.maskDataUri = this.buildRegionalMaskDataURI(w, h, regMode === 'linear-band' ? 'linear' : 'radial', st.posX, st.posY, st.width, st.feather, st.angle);
      }
      return st;
    }

    if (opt.type === 'tilt-shift') {
      const shape = opt.tsShape || 'horizontal';
      st.regionMode = shape;
      let curBlur, posX, posY, widthPct, featherPct, ang;
      if (mode === 'animated' && Array.isArray(opt.stops) && opt.stops.length >= 2) {
        const r = evalStops(opt.stops);
        curBlur = r.blur; posX = r.posX; posY = r.posY; widthPct = r.width; featherPct = r.feather; ang = r.angle; st.progress = Number(r.progress.toFixed(4));
      } else {
        const sb = Number(opt.tsBlur != null ? opt.tsBlur : 12);
        const eb = mode === 'static' ? sb : Number(opt.tsEndBlur != null ? opt.tsEndBlur : sb);
        const sx = Number(opt.tsPosX != null ? opt.tsPosX : 50);
        const sy = Number(opt.tsPos != null ? opt.tsPos : 50);
        const sw = Number(opt.tsWidth) > 0 ? Number(opt.tsWidth) : 20;
        const sf = Number(opt.tsFeather) > 0 ? Number(opt.tsFeather) : 15;
        let sa = Number(opt.tsAngle) || 0;
        if (shape === 'vertical' && Math.abs(sa) < 1e-4) sa = 90;
        const ex = Number(opt.tsEndPosX != null ? opt.tsEndPosX : sx);
        const ey = Number(opt.tsEndPos != null ? opt.tsEndPos : sy);
        const ew = Number(opt.tsEndWidth) > 0 ? Number(opt.tsEndWidth) : sw;
        const ef = Number(opt.tsEndFeather) > 0 ? Number(opt.tsEndFeather) : sf;
        let ea = Number(opt.tsEndAngle != null ? opt.tsEndAngle : sa);
        if (shape === 'vertical' && Math.abs(ea) < 1e-4 && Math.abs(Number(opt.tsAngle) || 0) < 1e-4) ea = 90;
        curBlur = sb + (eb - sb) * u;
        posX = sx + (ex - sx) * u;
        posY = sy + (ey - sy) * u;
        widthPct = sw + (ew - sw) * u;
        featherPct = sf + (ef - sf) * u;
        ang = this.lerpAngleShortest(sa, ea, u);
      }
      st.blur = Number(Math.max(0, curBlur).toFixed(2));
      st.posX = Number(posX.toFixed(2));
      st.posY = Number(posY.toFixed(2));
      st.width = Number(widthPct.toFixed(2));
      st.feather = Number(featherPct.toFixed(2));
      st.angle = Number(ang.toFixed(2));
      st.maskDataUri = this.buildRegionalMaskDataURI(w, h, shape, st.posX, st.posY, st.width, st.feather, st.angle);
      st.filterBypass = st.blur < 0.05;
      st.filterAttr = st.filterBypass ? '' : 'filter="url(#opt-ts-blur)"';
      return st;
    }

    if (opt.type === 'motion-blur') {
      const sb = Number(opt.mbInt) || 0;
      const eb = Number(opt.mbEndInt != null ? opt.mbEndInt : sb);
      const sa = Number(opt.mbAng) || 0;
      const ea = Number(opt.mbEndAng != null ? opt.mbEndAng : sa);
      let curInt = sb;
      let curAng = sa;
      if (mode === 'animated') {
        curAng = this.lerpAngleShortest(sa, ea, u);
        const env = String(opt.mbEnvelope || '').toLowerCase().trim();
        if (env === 'ramp-peak-ramp') {
          curInt = Math.max(sb, eb) * evalEnv(rawP, opt.mbRampRatio);
        } else if (env === 'ramp-in') {
          curInt = Math.max(sb, eb) * u;
        } else if (env === 'ramp-out') {
          curInt = Math.max(sb, eb) * (1.0 - u);
        } else {
          curInt = sb + (eb - sb) * u;
        }
      }
      st.blur = Number(Math.max(0, curInt).toFixed(2));
      st.blurX = st.blur;
      st.blurY = 0;
      st.mbAngle = Number(curAng.toFixed(2));
      st.angle = st.mbAngle;
      const cx = (w * 0.5).toFixed(2);
      const cy = (h * 0.5).toFixed(2);
      st.mbOuterRotate = `rotate(${st.mbAngle.toFixed(2)}, ${cx}, ${cy})`;
      st.mbInnerRotate = `rotate(${(-st.mbAngle).toFixed(2)}, ${cx}, ${cy})`;
      st.filterBypass = st.blur < 0.05;
      st.filterAttr = st.filterBypass ? '' : 'filter="url(#opt-mb-blur)"';
      return st;
    }

    if (opt.type === 'vignette') {
      const sInt = opt.vigIntensity != null ? Number(opt.vigIntensity) : 0.65;
      const eInt = mode === 'static' ? sInt : (opt.vigEndIntensity != null ? Number(opt.vigEndIntensity) : sInt);
      const sRad = Number(opt.vigRadius) > 0 ? Number(opt.vigRadius) : 65;
      const eRad = mode === 'static' ? sRad : (Number(opt.vigEndRadius) > 0 ? Number(opt.vigEndRadius) : sRad);
      const sSoft = Number(opt.vigSoftness) > 0 ? Number(opt.vigSoftness) : 35;
      const eSoft = mode === 'static' ? sSoft : (Number(opt.vigEndSoftness) > 0 ? Number(opt.vigEndSoftness) : sSoft);
      const sRnd = Number(opt.vigRoundness) > 0 ? Number(opt.vigRoundness) : 1.0;
      const eRnd = mode === 'static' ? sRnd : (Number(opt.vigEndRoundness) > 0 ? Number(opt.vigEndRoundness) : sRnd);
      const sx = opt.vigX != null ? Number(opt.vigX) : 50;
      const ex = mode === 'static' ? sx : (opt.vigEndX != null ? Number(opt.vigEndX) : sx);
      const sy = opt.vigY != null ? Number(opt.vigY) : 50;
      const ey = mode === 'static' ? sy : (opt.vigEndY != null ? Number(opt.vigEndY) : sy);
      const sCol = opt.vigColor || '#000000';
      const eCol = mode === 'static' ? sCol : (opt.vigEndColor || sCol);

      st.vigIntensity = Number(Math.max(0, Math.min(1, sInt + (eInt - sInt) * u)).toFixed(3));
      st.vigRadius = Number((sRad + (eRad - sRad) * u).toFixed(2));
      st.vigSoftness = Number((sSoft + (eSoft - sSoft) * u).toFixed(2));
      st.vigRoundness = Number((sRnd + (eRnd - sRnd) * u).toFixed(2));
      st.vigX = Number((sx + (ex - sx) * u).toFixed(2));
      st.vigY = Number((sy + (ey - sy) * u).toFixed(2));
      st.vigColor = this.lerpColorLinearSRGB(sCol, eCol, u);
      const inner = Math.max(0, Math.min(88, st.vigRadius - st.vigSoftness * 0.85));
      const outer = Math.max(inner + 10, Math.min(100, st.vigRadius + st.vigSoftness * 0.65));
      st.vigInnerOffset = Number(inner.toFixed(2));
      st.vigOuterOffset = Number(outer.toFixed(2));
      const cx = (st.vigX / 100.0) * w;
      const cy = (st.vigY / 100.0) * h;
      const baseR = Math.max(10, Math.hypot(w, h) * 0.5);
      const natSX = (w / Math.SQRT2) / baseR;
      const natSY = (h / Math.SQRT2) / baseR;
      let sxScale = natSX;
      let syScale = natSY;
      if (st.vigRoundness >= 1.0) {
        const blend = Math.min(1.0, st.vigRoundness - 1.0);
        sxScale = natSX + (1.0 - natSX) * blend;
        syScale = natSY + (1.0 - natSY) * blend;
      } else {
        const factor = Math.max(0.35, st.vigRoundness);
        if (natSX < natSY) sxScale = natSX * factor;
        else syScale = natSY * factor;
      }
      st.vigGradTransform = `translate(${cx.toFixed(2)}, ${cy.toFixed(2)}) scale(${sxScale.toFixed(4)}, ${syScale.toFixed(4)}) translate(${(-cx).toFixed(2)}, ${(-cy).toFixed(2)})`;
      st.filterBypass = st.vigIntensity < 0.005;
      return st;
    }

    if (opt.type === 'color-grade') {
      const sb = Number(opt.cgBrightness) > 0 ? Number(opt.cgBrightness) : 1.0;
      const eb = mode === 'static' ? sb : (Number(opt.cgEndBrightness) > 0 ? Number(opt.cgEndBrightness) : sb);
      const sc = Number(opt.cgContrast) > 0 ? Number(opt.cgContrast) : 1.0;
      const ec = mode === 'static' ? sc : (Number(opt.cgEndContrast) > 0 ? Number(opt.cgEndContrast) : sc);
      const ss = opt.cgSaturation != null ? Math.max(0, Number(opt.cgSaturation)) : 1.0;
      const es = mode === 'static' ? ss : (opt.cgEndSaturation != null ? Math.max(0, Number(opt.cgEndSaturation)) : ss);
      const stmp = Number(opt.cgTintTemp) || 0;
      const etmp = mode === 'static' ? stmp : (opt.cgEndTintTemp != null ? Number(opt.cgEndTintTemp) : stmp);

      st.cgBrightness = Number((sb + (eb - sb) * u).toFixed(3));
      st.cgContrast = Number((sc + (ec - sc) * u).toFixed(3));
      st.cgSaturation = Number((ss + (es - ss) * u).toFixed(3));
      st.cgTintTemp = Number((stmp + (etmp - stmp) * u).toFixed(2));
      const t = Math.max(-1, Math.min(1, st.cgTintTemp / 100.0));
      st.cgSlopeR = Number(Math.max(0, st.cgBrightness * st.cgContrast * (1.0 + 0.35 * t)).toFixed(3));
      st.cgSlopeG = Number(Math.max(0, st.cgBrightness * st.cgContrast * (1.0 + 0.05 * t)).toFixed(3));
      st.cgSlopeB = Number(Math.max(0, st.cgBrightness * st.cgContrast * (1.0 - 0.35 * t)).toFixed(3));
      st.cgIntercept = Number((0.5 * (1.0 - st.cgContrast)).toFixed(3));
      st.filterBypass = Math.abs(st.cgBrightness - 1) < 0.005 && Math.abs(st.cgContrast - 1) < 0.005 && Math.abs(st.cgSaturation - 1) < 0.005 && Math.abs(st.cgTintTemp) < 0.2;
      st.filterAttr = st.filterBypass ? '' : 'filter="url(#opt-grade)"';
      return st;
    }

    if (opt.type === 'chromatic-aberration') {
      const so = Number(opt.caOffset) || 0;
      const eo = Number(opt.caEndOffset != null ? opt.caEndOffset : so);
      const sa = Number(opt.caAngle) || 0;
      const ea = Number(opt.caEndAngle != null ? opt.caEndAngle : sa);
      let curOff = so;
      let curAng = sa;
      if (mode === 'animated') {
        curAng = this.lerpAngleShortest(sa, ea, u);
        const env = String(opt.caEnvelope || '').toLowerCase().trim();
        const caRatio = Number(opt.caRampRatio) > 0 ? Number(opt.caRampRatio) : opt.mbRampRatio;
        if (env === 'ramp-peak-ramp') {
          curOff = Math.max(so, eo) * evalEnv(rawP, caRatio);
        } else if (env === 'ramp-in') {
          curOff = Math.max(so, eo) * u;
        } else if (env === 'ramp-out') {
          curOff = Math.max(so, eo) * (1.0 - u);
        } else {
          curOff = so + (eo - so) * u;
        }
      }
      curOff = Math.max(0, Math.min(40, curOff));
      const rad = curAng * (Math.PI / 180.0);
      st.caOffset = Number(curOff.toFixed(2));
      st.caAngle = Number(curAng.toFixed(2));
      st.caDx = Number((curOff * Math.cos(rad)).toFixed(2));
      st.caDy = Number((curOff * Math.sin(rad)).toFixed(2));
      st.filterBypass = st.caOffset < 0.05;
      st.filterAttr = st.filterBypass ? '' : 'filter="url(#opt-chroma)"';
      return st;
    }

    if (opt.type === 'bloom') {
      const sThr = Number(opt.bloomThreshold) > 0 ? Number(opt.bloomThreshold) : 0.65;
      const eThr = mode === 'static' ? sThr : (Number(opt.bloomEndThreshold) > 0 ? Number(opt.bloomEndThreshold) : sThr);
      const sInt = opt.bloomIntensity != null ? Number(opt.bloomIntensity) : 0.85;
      const eInt = mode === 'static' ? sInt : (opt.bloomEndIntensity != null ? Number(opt.bloomEndIntensity) : sInt);
      const sRad = opt.bloomRadius != null ? Number(opt.bloomRadius) : 10;
      const eRad = mode === 'static' ? sRad : (opt.bloomEndRadius != null ? Number(opt.bloomEndRadius) : sRad);

      st.bloomThreshold = Number(Math.max(0.3, Math.min(0.95, sThr + (eThr - sThr) * u)).toFixed(3));
      st.bloomIntensity = Number(Math.max(0, Math.min(2.0, sInt + (eInt - sInt) * u)).toFixed(3));
      st.bloomRadius = Number(Math.max(0, Math.min(24, sRad + (eRad - sRad) * u)).toFixed(2));
      st.blur = st.bloomRadius;
      const gain = st.bloomIntensity / Math.max(0.08, 1.05 - st.bloomThreshold);
      const off = -st.bloomThreshold * gain;
      const ar = 0.299 * gain;
      const ag = 0.587 * gain;
      const ab = 0.114 * gain;
      st.bloomMatrix = `${gain.toFixed(3)} 0 0 0 ${off.toFixed(3)}  0 ${gain.toFixed(3)} 0 0 ${off.toFixed(3)}  0 0 ${gain.toFixed(3)} 0 ${off.toFixed(3)}  ${ar.toFixed(3)} ${ag.toFixed(3)} ${ab.toFixed(3)} 0 ${off.toFixed(3)}`;
      st.filterBypass = st.bloomIntensity < 0.01 || st.bloomRadius < 0.05;
      st.filterAttr = st.filterBypass ? '' : 'filter="url(#opt-bloom)"';
      return st;
    }

    return st;
  },

  sampleOpticalCycle(opt, camDur, camLoop, w, h, numSteps = 16, camCfg = null) {
    const coord = (opt && opt.coord) || {};
    const syncTiming = String(coord.syncTiming || 'none').toLowerCase().trim();
    const delay = Math.max(0, Number(syncTiming !== 'none' && camCfg ? camCfg.startDelay : opt.startDelay) || 0);
    let dur = Number(syncTiming === 'camera-move' && camCfg ? camCfg.camDuration : opt.focusDur) > 0
      ? Number(syncTiming === 'camera-move' && camCfg ? camCfg.camDuration : opt.focusDur)
      : (Number(camDur) > 0 ? Number(camDur) : 4.0);
    const h0 = Math.max(0, Number(syncTiming === 'camera-move' && camCfg ? camCfg.holdStart : opt.holdStart) || 0);
    const h1 = Math.max(0, Number(syncTiming === 'camera-move' && camCfg ? camCfg.holdEnd : opt.holdEnd) || 0);
    let loopMode = String(syncTiming !== 'none' && camCfg && camCfg.camLoop ? camCfg.camLoop : (opt.optLoop || '')).toLowerCase().trim();
    if (!loopMode || loopMode === 'inherit-camera') {
      loopMode = String(camLoop || 'once').toLowerCase().trim() || 'once';
    }
    let passSpan = h0 + dur + h1;
    if (syncTiming === 'camera-stops' && camCfg && camCfg.motion === 'multi-stop' && Array.isArray(camCfg.stops) && camCfg.stops.length >= 2) {
      passSpan = Math.max(0, Number(camCfg.stops[0].holdDur) || 0);
      for (let i = 1; i < camCfg.stops.length; i++) {
        passSpan += (Number(camCfg.stops[i].travelDur) > 0 ? Number(camCfg.stops[i].travelDur) : 1.5) + Math.max(0, Number(camCfg.stops[i].holdDur) || 0);
      }
    } else if (Array.isArray(opt.stops) && opt.stops.length >= 2) {
      passSpan = Math.max(0, Number(opt.stops[0].holdDur) || 0);
      for (let i = 1; i < opt.stops.length; i++) {
        passSpan += (Number(opt.stops[i].travelDur) > 0 ? Number(opt.stops[i].travelDur) : 1.0) + Math.max(0, Number(opt.stops[i].holdDur) || 0);
      }
    }
    if (passSpan <= 0) passSpan = 4.0;
    const cycleSpan = loopMode === 'pingpong' ? (passSpan * 2.0) : passSpan;
    const repeatCount = loopMode === 'once' ? '1' : 'indefinite';
    const samples = [];
    const keyTimes = [];
    for (let i = 0; i <= numSteps; i++) {
      const kt = i / numSteps;
      const t = delay + kt * cycleSpan;
      if (camCfg) {
        const cs = this.evaluateCameraStateAtTime(camCfg, t, w, h);
        samples.push(this.evaluateCoordinatedOpticalAtTime(opt, camCfg, cs, t, w, h));
      } else {
        samples.push(this.evaluateOpticalAtTime(opt, t, camDur, camLoop, w, h));
      }
      keyTimes.push(kt.toFixed(4));
    }
    return {
      beginAttr: delay > 0 ? `begin="${delay.toFixed(3)}s"` : 'begin="0s"',
      durAttr: `dur="${Number(cycleSpan.toFixed(3))}s"`,
      repeatAttr: `repeatCount="${repeatCount}" fill="freeze"`,
      keyTimesStr: keyTimes.join(';'),
      samples
    };
  },

  computeCameraTransformWithBounds(w, h, zx, zy, zz, rollDeg = 0, clampToCanvas = true) {
    const cw = Number(w) > 0 ? Number(w) : 1280;
    const ch = Number(h) > 0 ? Number(h) : 720;
    const rawZoom = Number(zz) > 0 ? Number(zz) : 1.0;
    const safeZoom = clampToCanvas ? Math.max(1.0, rawZoom) : Math.max(0.1, rawZoom);
    const vw = cw / safeZoom;
    const vh = ch / safeZoom;
    let cx = ((zx !== undefined && zx !== null ? Number(zx) : 50) / 100.0) * cw;
    let cy = ((zy !== undefined && zy !== null ? Number(zy) : 50) / 100.0) * ch;
    const roll = Number(rollDeg) || 0;
    const rad = roll * (Math.PI / 180.0);
    const cosR = Math.cos(rad);
    const sinR = Math.sin(rad);

    if (clampToCanvas) {
      if (Math.abs(roll) <= 0.001) {
        let vx = cx - (vw / 2.0);
        let vy = cy - (vh / 2.0);
        if (vx < 0) vx = 0;
        if (vy < 0) vy = 0;
        if (vx + vw > cw) vx = cw - vw;
        if (vy + vh > ch) vy = ch - vh;
        const tx = -vx * safeZoom;
        const ty = -vy * safeZoom;
        return {
          translateX: tx,
          translateY: ty,
          scale: safeZoom,
          roll: 0,
          transform: `translate3d(${tx.toFixed(3)}px, ${ty.toFixed(3)}px, 0px) scale(${safeZoom.toFixed(4)})`
        };
      }
      const hx = (vw * 0.5) * Math.abs(cosR) + (vh * 0.5) * Math.abs(sinR);
      const hy = (vw * 0.5) * Math.abs(sinR) + (vh * 0.5) * Math.abs(cosR);
      if (2.0 * hx <= cw) cx = Math.max(hx, Math.min(cw - hx, cx));
      else cx = cw * 0.5;
      if (2.0 * hy <= ch) cy = Math.max(hy, Math.min(ch - hy, cy));
      else cy = ch * 0.5;
    }

    const tx = (cw * 0.5) - safeZoom * (cx * cosR - cy * sinR);
    const ty = (ch * 0.5) - safeZoom * (cx * sinR + cy * cosR);
    const rotStr = Math.abs(roll) > 0.001 ? ` rotateZ(${roll.toFixed(3)}deg)` : '';
    return {
      translateX: tx,
      translateY: ty,
      scale: safeZoom,
      roll: roll,
      transform: `translate3d(${tx.toFixed(3)}px, ${ty.toFixed(3)}px, 0px)${rotStr} scale(${safeZoom.toFixed(4)})`
    };
  },

  projectScenePointToViewport(xPct, yPct, canvasW, canvasH, camState) {
    const cw = Number(canvasW) > 0 ? Number(canvasW) : 1280;
    const ch = Number(canvasH) > 0 ? Number(canvasH) : 720;
    const sx = ((Number(xPct) || 0) / 100.0) * cw;
    const sy = ((Number(yPct) || 0) / 100.0) * ch;
    const z = (camState && Number(camState.scale) > 0) ? Number(camState.scale) : 1.0;
    const roll = (camState && Number(camState.roll)) || 0;
    const rad = roll * (Math.PI / 180.0);
    const cosR = Math.cos(rad);
    const sinR = Math.sin(rad);
    const tx = (camState && Number(camState.translateX)) || 0;
    const ty = (camState && Number(camState.translateY)) || 0;
    const screenX = tx + z * (sx * cosR - sy * sinR);
    const screenY = ty + z * (sx * sinR + sy * cosR);
    return {
      x: (screenX / cw) * 100.0,
      y: (screenY / ch) * 100.0
    };
  },

  resolveCameraTargetPosition(targetType, targetID, fallbackX, fallbackY, canvasW = 1280, canvasH = 720) {
    const cleanType = String(targetType || '').toLowerCase().trim();
    const cleanID = String(targetID || '').trim();
    const fx = Number.isFinite(Number(fallbackX)) ? Number(fallbackX) : 50;
    const fy = Number.isFinite(Number(fallbackY)) ? Number(fallbackY) : 50;
    if (!cleanType || cleanType === 'coords' || cleanType === 'none' || !cleanID) {
      return { x: fx, y: fy, missing: false };
    }
    const cw = Number(canvasW) > 0 ? Number(canvasW) : 1280;
    const ch = Number(canvasH) > 0 ? Number(canvasH) : 720;

    if (cleanType === 'node' && typeof window !== 'undefined' && window.DiagramNodes) {
      const rawID = cleanID.replace(/^node-/, '');
      const n = (typeof window.DiagramNodes.getNode === 'function')
        ? (window.DiagramNodes.getNode(rawID) || window.DiagramNodes.getNode(cleanID))
        : (Array.isArray(window.DiagramNodes.list) ? window.DiagramNodes.list.find((it) => String(it.id) === rawID || String(it.id) === cleanID) : null);
      if (n) return { x: Number(n.x) || 0, y: Number(n.y) || 0, missing: false };
      return { x: fx, y: fy, missing: true };
    }

    if (cleanType === 'image' && typeof window !== 'undefined' && window.ImageObjects) {
      const rawID = cleanID.replace(/^image-/, '');
      const img = (typeof window.ImageObjects.getImage === 'function')
        ? (window.ImageObjects.getImage(cleanID) || window.ImageObjects.getImage('image-' + rawID) || window.ImageObjects.getImage(rawID))
        : (Array.isArray(window.ImageObjects.list) ? window.ImageObjects.list.find((it) => String(it.id) === cleanID || String(it.id) === 'image-' + rawID || String(it.id) === rawID) : null);
      if (img) return { x: Number(img.x) || 0, y: Number(img.y) || 0, missing: false };
      return { x: fx, y: fy, missing: true };
    }

    if (cleanType === 'lite' && typeof window !== 'undefined' && window.LiteEffects) {
      const rawID = cleanID.replace(/^lite-/, '');
      const le = (typeof window.LiteEffects.getLiteEffect === 'function')
        ? (window.LiteEffects.getLiteEffect(rawID) || window.LiteEffects.getLiteEffect(cleanID))
        : (Array.isArray(window.LiteEffects.list) ? window.LiteEffects.list.find((it) => String(it.id) === rawID || String(it.id) === cleanID) : null);
      if (le) {
        if (le.kind === 'flow-lite' && Array.isArray(le.points) && le.points.length >= 2) {
          let sumX = 0, sumY = 0;
          le.points.forEach((pt) => { sumX += Number(pt.x) || 0; sumY += Number(pt.y) || 0; });
          return { x: sumX / le.points.length, y: sumY / le.points.length, missing: false };
        }
        return { x: ((Number(le.x) || 0) / cw) * 100.0, y: ((Number(le.y) || 0) / ch) * 100.0, missing: false };
      }
      return { x: fx, y: fy, missing: true };
    }

    if (cleanType === 'group' && typeof window !== 'undefined') {
      const gid = cleanID.startsWith('group-') ? cleanID : ('group-' + cleanID);
      if (window.EngineBridge && typeof window.EngineBridge.isReady === 'function' && window.EngineBridge.isReady() && typeof window.EngineBridge.getGroupBounds === 'function') {
        const b = window.EngineBridge.getGroupBounds(gid, cw, ch);
        if (b && b.success) {
          return { x: (Number(b.minX) + Number(b.maxX)) * 0.5, y: (Number(b.minY) + Number(b.maxY)) * 0.5, missing: false };
        }
      }
      return { x: fx, y: fy, missing: true };
    }

    return { x: fx, y: fy, missing: false };
  },

  prepareResolvedCameraConfig(c, w, h) {
    const cp = JSON.parse(JSON.stringify(c || {}));
    if (cp.motion === 'tracking' && cp.trackTargetType && cp.trackTargetType !== 'coords' && cp.trackTargetType !== 'none') {
      const res = this.resolveCameraTargetPosition(cp.trackTargetType, cp.trackTargetId, cp.endX, cp.endY, w, h);
      cp.endX = res.x;
      cp.endY = res.y;
      cp.targetMissing = res.missing;
    }
    if (Array.isArray(cp.stops)) {
      let anyMissing = false;
      cp.stops = cp.stops.map((st, idx) => {
        const sCopy = Object.assign({}, st);
        if (!(Number(sCopy.zoom) > 0)) sCopy.zoom = 1.0;
        if (!sCopy.id) sCopy.id = 'stop-' + (idx + 1);
        if (!sCopy.name) sCopy.name = 'Stop ' + (idx + 1);
        if (sCopy.targetType && sCopy.targetType !== 'coords' && sCopy.targetType !== 'none' && sCopy.targetId) {
          const res = this.resolveCameraTargetPosition(sCopy.targetType, sCopy.targetId, sCopy.x, sCopy.y, w, h);
          sCopy.x = res.x + (Number(sCopy.offsetX) || 0);
          sCopy.y = res.y + (Number(sCopy.offsetY) || 0);
          if (res.missing) {
            sCopy.targetMissing = true;
            anyMissing = true;
          }
        }
        return sCopy;
      });
      if (anyMissing) cp.targetMissing = true;
    }
    return cp;
  },

  evaluateCameraPhase(c, timeSec) {
    const delay = Math.max(0, Number(c.startDelay) || 0);
    if (timeSec < delay) {
      return { u: 0, rawProgress: 0, isHolding: true };
    }
    const elapsed = timeSec - delay;
    const dur = Math.max(0.1, Number(c.camDuration) || Number(c.duration) || 7.0);
    const h0 = Math.max(0, Number(c.holdStart) || 0);
    const h1 = Math.max(0, Number(c.holdEnd) || 0);
    const loopMode = String(c.camLoop || c.loop || 'once').toLowerCase().trim() || 'once';

    const applyEase = (p) => {
      const clamped = Math.max(0, Math.min(1, p));
      if (c.easing) return this.evaluateOpticalEasing(c.easing, clamped);
      if (c.motion === 'whip-pan') return this.evaluateOpticalEasing('whip', clamped);
      if (c.motion === 'ken-burns') {
        if (loopMode === 'pingpong') return this.solveBezier(0.42, 0, 0.58, 1, clamped);
        return this.solveBezier(0.37, 0, 0.63, 1, clamped);
      }
      return this.evaluateOpticalEasing('ease-in-out', clamped);
    };

    if (loopMode === 'pingpong') {
      if (h0 === 0 && h1 === 0) {
        const cycles = Math.floor(elapsed / dur);
        const rem = Math.max(0, Math.min(1, (elapsed - cycles * dur) / dur));
        const rawP = (cycles % 2 === 1) ? (1.0 - rem) : rem;
        return { u: applyEase(rawP), rawProgress: rawP, isHolding: false };
      }
      const totalCycle = h0 + dur + h1 + dur;
      const rem = elapsed % totalCycle;
      if (rem <= h0) return { u: 0, rawProgress: 0, isHolding: true };
      if (rem < h0 + dur) {
        const rawP = (rem - h0) / dur;
        return { u: applyEase(rawP), rawProgress: rawP, isHolding: false };
      }
      if (rem <= h0 + dur + h1) return { u: 1, rawProgress: 1, isHolding: true };
      const rev = Math.max(0, Math.min(1, (rem - (h0 + dur + h1)) / dur));
      return { u: 1.0 - applyEase(rev), rawProgress: 1.0 - rev, isHolding: false };
    }
    if (loopMode === 'loop') {
      const passSpan = h0 + dur + h1;
      const rem = elapsed % passSpan;
      if (rem <= h0) return { u: 0, rawProgress: 0, isHolding: true };
      if (rem < h0 + dur) {
        const rawP = (rem - h0) / dur;
        return { u: applyEase(rawP), rawProgress: rawP, isHolding: false };
      }
      return { u: 1, rawProgress: 1, isHolding: h1 > 0 };
    }
    // once
    if (elapsed < h0 || (h0 > 0 && elapsed <= h0)) return { u: 0, rawProgress: 0, isHolding: true };
    if (elapsed < h0 + dur) {
      const rawP = (elapsed - h0) / dur;
      return { u: applyEase(rawP), rawProgress: rawP, isHolding: false };
    }
    return { u: 1, rawProgress: 1, isHolding: true };
  },

  evaluateCameraShakeOffset(c, timeSec, rawProgress, isHolding) {
    let amp = Number(c.shakeIntensity) || 0;
    if (amp <= 0 && c.motion === 'camera-shake') amp = 1.2;
    if (amp <= 0) return { dx: 0, dy: 0, dRoll: 0 };
    const delay = Math.max(0, Number(c.startDelay) || 0);
    if (timeSec < delay) return { dx: 0, dy: 0, dRoll: 0 };
    let freq = Number(c.shakeFreq) > 0 ? Number(c.shakeFreq) : 8.0;
    freq = Math.max(0.5, Math.min(30.0, freq));

    let envGain = 1.0;
    const env = String(c.shakeEnvelope || 'continuous').toLowerCase().trim();
    if (env === 'decay') {
      if (isHolding && rawProgress >= 1.0) return { dx: 0, dy: 0, dRoll: 0 };
      envGain = Math.pow(Math.max(0, 1.0 - rawProgress), 1.8);
    } else if (env === 'peak') {
      if (isHolding) return { dx: 0, dy: 0, dRoll: 0 };
      envGain = Math.sin(Math.max(0, Math.min(1, rawProgress)) * Math.PI);
    }
    if (envGain <= 1e-4) return { dx: 0, dy: 0, dRoll: 0 };

    const t = (timeSec - delay) * freq * 2.0 * Math.PI;
    const nx = 0.55 * Math.sin(t) + 0.30 * Math.sin(t * 1.73205 + 1.1) + 0.15 * Math.cos(t * 2.64575 + 2.3);
    const ny = 0.55 * Math.cos(t * 1.14142 + 0.7) + 0.30 * Math.sin(t * 1.93185 + 3.1) + 0.15 * Math.sin(t * 2.82843 + 0.4);
    const nr = 0.60 * Math.sin(t * 0.86602 + 1.9) + 0.40 * Math.cos(t * 1.61803 + 0.5);
    return {
      dx: amp * envGain * nx,
      dy: amp * envGain * ny,
      dRoll: (amp * 0.45) * envGain * nr
    };
  },

  computeMultiStopTangents(stops) {
    const n = Array.isArray(stops) ? stops.length : 0;
    const tx = new Array(n).fill(0);
    const ty = new Array(n).fill(0);
    if (n < 2) return { tx, ty };
    for (let i = 1; i < n - 1; i++) {
      if (Number(stops[i].holdDur) > 0) {
        tx[i] = 0;
        ty[i] = 0;
        continue;
      }
      const p0x = Number(stops[i - 1].x) || 0, p0y = Number(stops[i - 1].y) || 0;
      const p1x = Number(stops[i].x) || 0, p1y = Number(stops[i].y) || 0;
      const p2x = Number(stops[i + 1].x) || 0, p2y = Number(stops[i + 1].y) || 0;
      const d01 = Math.pow(Math.hypot(p1x - p0x, p1y - p0y), 0.5);
      const d12 = Math.pow(Math.hypot(p2x - p1x, p2y - p1y), 0.5);
      if (d01 < 1e-4 || d12 < 1e-4) {
        tx[i] = 0.5 * (p2x - p0x);
        ty[i] = 0.5 * (p2y - p0y);
        continue;
      }
      const w0 = d12 / (d01 * (d01 + d12));
      const w2 = d01 / (d12 * (d01 + d12));
      tx[i] = (w0 * (p1x - p0x) + w2 * (p2x - p1x)) * d12;
      ty[i] = (w0 * (p1y - p0y) + w2 * (p2y - p1y)) * d12;
    }
    return { tx, ty };
  },

  evalHermite1D(p1, p2, m1, m2, u) {
    const u2 = u * u;
    const u3 = u2 * u;
    return (2 * u3 - 3 * u2 + 1) * p1 + (u3 - 2 * u2 + u) * m1 + (-2 * u3 + 3 * u2) * p2 + (u3 - u2) * m2;
  },

  evaluateMultiStopCore(c, stops, timeSec) {
    if (!Array.isArray(stops) || stops.length === 0) {
      return {
        zx: Number(c.startX) || 50,
        zy: Number(c.startY) || 50,
        zz: Number(c.startZoom) > 0 ? Number(c.startZoom) : 1.0,
        roll: Number(c.startRoll) || 0,
        progress: 0,
        rawProgress: 0,
        activeStop: 0,
        isHolding: true
      };
    }
    const s0 = stops[0];
    const delay = Math.max(0, Number(c.startDelay) || 0);
    if (stops.length === 1 || timeSec < delay) {
      return {
        zx: Number(s0.x) || 50,
        zy: Number(s0.y) || 50,
        zz: Number(s0.zoom) > 0 ? Number(s0.zoom) : 1.0,
        roll: Number(s0.roll) || 0,
        progress: 0,
        rawProgress: 0,
        activeStop: 0,
        isHolding: true
      };
    }
    const elapsed = timeSec - delay;
    const h0 = Math.max(0, Number(s0.holdDur) || 0);
    let totalForward = h0;
    for (let i = 1; i < stops.length; i++) {
      const td = Number(stops[i].travelDur) > 0 ? Number(stops[i].travelDur) : 1.5;
      totalForward += td + Math.max(0, Number(stops[i].holdDur) || 0);
    }
    if (totalForward <= 0) {
      return { zx: Number(s0.x) || 50, zy: Number(s0.y) || 50, zz: Number(s0.zoom) || 1, roll: Number(s0.roll) || 0, progress: 0, rawProgress: 0, activeStop: 0, isHolding: true };
    }
    const loopMode = String(c.camLoop || c.loop || 'once').toLowerCase().trim() || 'once';
    let localSec = elapsed;
    if (loopMode === 'pingpong') {
      const cyc = totalForward * 2.0;
      const rem = elapsed % cyc;
      localSec = rem <= totalForward ? rem : (cyc - rem);
    } else if (loopMode === 'loop') {
      localSec = elapsed % totalForward;
    } else if (elapsed >= totalForward) {
      const lastIdx = stops.length - 1;
      const last = stops[lastIdx];
      return {
        zx: Number(last.x) || 50,
        zy: Number(last.y) || 50,
        zz: Number(last.zoom) > 0 ? Number(last.zoom) : 1.0,
        roll: Number(last.roll) || 0,
        progress: 1,
        rawProgress: 1,
        activeStop: lastIdx,
        isHolding: true
      };
    }
    const rawProgress = Math.max(0, Math.min(1, localSec / totalForward));
    if (localSec <= h0 && h0 > 0) {
      return {
        zx: Number(s0.x) || 50,
        zy: Number(s0.y) || 50,
        zz: Number(s0.zoom) > 0 ? Number(s0.zoom) : 1.0,
        roll: Number(s0.roll) || 0,
        progress: 0,
        rawProgress,
        activeStop: 0,
        isHolding: true
      };
    }
    const tang = this.computeMultiStopTangents(stops);
    let cursor = h0;
    for (let i = 1; i < stops.length; i++) {
      const prev = stops[i - 1];
      const curr = stops[i];
      const td = Number(curr.travelDur) > 0 ? Number(curr.travelDur) : 1.5;
      const hd = Math.max(0, Number(curr.holdDur) || 0);
      if (localSec < cursor + td) {
        const segP = Math.max(0, Math.min(1, (localSec - cursor) / td));
        const easeName = curr.easing || c.easing || 'cinematic';
        const u = this.evaluateOpticalEasing(easeName, segP);
        const px = this.evalHermite1D(Number(prev.x) || 0, Number(curr.x) || 0, tang.tx[i - 1], tang.tx[i], u);
        const py = this.evalHermite1D(Number(prev.y) || 0, Number(curr.y) || 0, tang.ty[i - 1], tang.ty[i], u);
        const z0 = Math.max(0.1, Number(prev.zoom) > 0 ? Number(prev.zoom) : 1.0);
        const z1 = Math.max(0.1, Number(curr.zoom) > 0 ? Number(curr.zoom) : 1.0);
        const pz = z0 * Math.pow(z1 / z0, u);
        const pr = (Number(prev.roll) || 0) + ((Number(curr.roll) || 0) - (Number(prev.roll) || 0)) * u;
        return { zx: px, zy: py, zz: pz, roll: pr, progress: u, rawProgress, activeStop: i, isHolding: false };
      }
      cursor += td;
      if (localSec <= cursor + hd) {
        return {
          zx: Number(curr.x) || 50,
          zy: Number(curr.y) || 50,
          zz: Number(curr.zoom) > 0 ? Number(curr.zoom) : 1.0,
          roll: Number(curr.roll) || 0,
          progress: 1,
          rawProgress,
          activeStop: i,
          isHolding: true
        };
      }
      cursor += hd;
    }
    const lastIdx = stops.length - 1;
    const last = stops[lastIdx];
    return {
      zx: Number(last.x) || 50,
      zy: Number(last.y) || 50,
      zz: Number(last.zoom) > 0 ? Number(last.zoom) : 1.0,
      roll: Number(last.roll) || 0,
      progress: 1,
      rawProgress: 1,
      activeStop: lastIdx,
      isHolding: true
    };
  },

  evaluateCameraCore(c, resolvedStops, timeSec, w, h) {
    const cw = Number(w) > 0 ? Number(w) : 1280;
    const ch = Number(h) > 0 ? Number(h) : 720;
    const clamp = c.clampToCanvas !== false;
    const sz = Number(c.startZoom) > 0 ? Number(c.startZoom) : 1.0;
    const ez = Number(c.endZoom) > 0 ? Number(c.endZoom) : sz;
    const sx = c.startX !== undefined ? Number(c.startX) : 50;
    const sy = c.startY !== undefined ? Number(c.startY) : 50;
    let ex = c.endX !== undefined ? Number(c.endX) : sx;
    let ey = c.endY !== undefined ? Number(c.endY) : sy;

    if (c.motion === 'multi-stop') {
      const ms = this.evaluateMultiStopCore(c, resolvedStops, timeSec);
      const sh = this.evaluateCameraShakeOffset(c, timeSec, ms.rawProgress, ms.isHolding);
      const zx = ms.zx + sh.dx;
      const zy = ms.zy + sh.dy;
      const roll = ms.roll + sh.dRoll;
      const tf = this.computeCameraTransformWithBounds(cw, ch, zx, zy, ms.zz, roll, clamp);
      return {
        motion: c.motion,
        mode: c.mode || '',
        progress: ms.progress,
        rawProgress: ms.rawProgress,
        focalX: zx,
        focalY: zy,
        scale: tf.scale,
        roll: roll,
        translateX: tf.translateX,
        translateY: tf.translateY,
        rotateX: Number(c.tiltX) || 0,
        rotateY: Number(c.tiltY) || 0,
        transform: tf.transform,
        stage3d: '',
        activeStopIndex: ms.activeStop,
        isHolding: ms.isHolding
      };
    }

    if (['ken-burns', 'pan', 'whip-pan', 'push-in', 'pull-back', 'tracking', 'reveal', 'camera-roll'].includes(c.motion)) {
      const ph = this.evaluateCameraPhase(c, timeSec);
      const startZ = sz;
      let endZ = ez;
      if ((c.motion === 'pan' || c.motion === 'whip-pan') && Math.abs(ez - 1.3) < 1e-6 && Math.abs(sz - 1.0) < 1e-6) {
        endZ = startZ;
      }
      if (c.motion === 'tracking' && c.trackTargetType && c.trackTargetType !== 'coords' && c.trackTargetType !== 'none') {
        const res = this.resolveCameraTargetPosition(c.trackTargetType, c.trackTargetId, ex, ey, cw, ch);
        ex = res.x;
        ey = res.y;
      }
      let zx = sx + (ex - sx) * ph.u;
      let zy = sy + (ey - sy) * ph.u;
      let zz;
      if (c.motion === 'ken-burns' && !c.easing && !(Number(c.startDelay) > 0) && !(Number(c.holdStart) > 0) && !(Number(c.holdEnd) > 0)) {
        zz = startZ + (endZ - startZ) * ph.u;
      } else {
        const z0 = Math.max(0.1, startZ);
        const z1 = Math.max(0.1, endZ);
        zz = z0 * Math.pow(z1 / z0, ph.u);
      }
      let roll = (Number(c.startRoll) || 0) + ((Number(c.endRoll) || 0) - (Number(c.startRoll) || 0)) * ph.u;
      const sh = this.evaluateCameraShakeOffset(c, timeSec, ph.rawProgress, ph.isHolding);
      zx += sh.dx;
      zy += sh.dy;
      roll += sh.dRoll;
      const tf = this.computeCameraTransformWithBounds(cw, ch, zx, zy, zz, roll, clamp);
      return {
        motion: c.motion,
        mode: c.mode || '',
        progress: ph.u,
        rawProgress: ph.rawProgress,
        focalX: zx,
        focalY: zy,
        scale: tf.scale,
        roll: roll,
        translateX: tf.translateX,
        translateY: tf.translateY,
        rotateX: Number(c.tiltX) || 0,
        rotateY: Number(c.tiltY) || 0,
        transform: tf.transform,
        stage3d: '',
        activeStopIndex: 0,
        isHolding: ph.isHolding
      };
    }

    if (c.motion === 'camera-shake') {
      const ph = this.evaluateCameraPhase(c, timeSec);
      let zx = sx;
      let zy = sy;
      if ((ex !== 0 || ey !== 0) && (ex !== sx || ey !== sy)) {
        zx = sx + (ex - sx) * ph.u;
        zy = sy + (ey - sy) * ph.u;
      }
      let roll = (Number(c.startRoll) || 0) + ((Number(c.endRoll) || 0) - (Number(c.startRoll) || 0)) * ph.u;
      const sh = this.evaluateCameraShakeOffset(c, timeSec, ph.rawProgress, ph.isHolding);
      zx += sh.dx;
      zy += sh.dy;
      roll += sh.dRoll;
      const tf = this.computeCameraTransformWithBounds(cw, ch, zx, zy, sz, roll, clamp);
      return {
        motion: c.motion,
        mode: c.mode || '',
        progress: ph.u,
        rawProgress: ph.rawProgress,
        focalX: zx,
        focalY: zy,
        scale: tf.scale,
        roll: roll,
        translateX: tf.translateX,
        translateY: tf.translateY,
        rotateX: 0,
        rotateY: 0,
        transform: tf.transform,
        stage3d: '',
        activeStopIndex: 0,
        isHolding: ph.isHolding && String(c.shakeEnvelope || 'continuous').toLowerCase() !== 'continuous' && timeSec < (Number(c.startDelay) || 0)
      };
    }

    if (c.motion === 'handheld-drift') {
      const sway = c.sway !== undefined ? Number(c.sway) : 1.4;
      const breatheRatio = (c.breathe !== undefined ? Number(c.breathe) : 1.8) / 100.0;
      const baseZoom = Math.max(1.06, sz > 1.0 ? sz : 1.1);
      const delay = Math.max(0, Number(c.startDelay) || 0);
      if (timeSec < delay) {
        const tf = this.computeCameraTransformWithBounds(cw, ch, sx, sy, baseZoom, 0, clamp);
        return {
          motion: c.motion,
          progress: 0,
          rawProgress: 0,
          focalX: sx,
          focalY: sy,
          scale: tf.scale,
          roll: 0,
          translateX: tf.translateX,
          translateY: tf.translateY,
          rotateX: 0,
          rotateY: 0,
          transform: tf.transform,
          stage3d: '',
          activeStopIndex: 0,
          isHolding: true
        };
      }
      const ph = this.evaluateCameraPhase(c, timeSec);
      const tNorm = ph.rawProgress;
      const kfs = [
        [0.000, 0.0, 0.0, 0.0, 0.0],
        [0.125, 0.50 * sway, -0.35 * sway, 0.35 * breatheRatio, 0.18],
        [0.250, 0.70 * sway, 0.15 * sway, 0.75 * breatheRatio, -0.12],
        [0.375, 0.25 * sway, 0.55 * sway, 0.45 * breatheRatio, -0.28],
        [0.500, -0.45 * sway, 0.30 * sway, 0.90 * breatheRatio, 0.15],
        [0.625, -0.65 * sway, -0.25 * sway, 0.50 * breatheRatio, 0.25],
        [0.750, -0.30 * sway, -0.55 * sway, 0.20 * breatheRatio, -0.18],
        [0.875, 0.20 * sway, -0.25 * sway, 0.10 * breatheRatio, -0.08],
        [1.000, 0.0, 0.0, 0.0, 0.0]
      ];
      let prev = kfs[0], next = kfs[1];
      for (let i = 0; i < kfs.length - 1; i++) {
        if (tNorm >= kfs[i][0] && tNorm <= kfs[i + 1][0]) {
          prev = kfs[i];
          next = kfs[i + 1];
          break;
        }
      }
      const span = next[0] - prev[0];
      const segP = span > 0 ? (tNorm - prev[0]) / span : 0;
      const smoothP = segP * segP * (3.0 - 2.0 * segP);
      const curZx = sx + prev[1] + (next[1] - prev[1]) * smoothP;
      const curZy = sy + prev[2] + (next[2] - prev[2]) * smoothP;
      const curZz = baseZoom * (1.0 + prev[3] + (next[3] - prev[3]) * smoothP);
      const curRoll = prev[4] + (next[4] - prev[4]) * smoothP;
      const tf = this.computeCameraTransformWithBounds(cw, ch, curZx, curZy, curZz, curRoll, clamp);
      return {
        motion: c.motion,
        progress: tNorm,
        rawProgress: tNorm,
        focalX: curZx,
        focalY: curZy,
        scale: tf.scale,
        roll: curRoll,
        translateX: tf.translateX,
        translateY: tf.translateY,
        rotateX: 0,
        rotateY: 0,
        transform: tf.transform,
        stage3d: '',
        activeStopIndex: 0,
        isHolding: ph.isHolding
      };
    }

    if (c.motion === 'perspective-tilt') {
      let pitch = Number(c.tiltX) || 0;
      let yaw = Number(c.tiltY) || 0;
      let zx = sx, zy = sy, zz = sz, roll = Number(c.startRoll) || 0;
      let holding = true;
      let u = 0, rawP = 0;
      if (String(c.mode || '').toLowerCase().trim() === 'animated') {
        const ph = this.evaluateCameraPhase(c, timeSec);
        u = ph.u;
        rawP = ph.rawProgress;
        holding = ph.isHolding;
        const endPitch = c.endTiltX !== undefined ? Number(c.endTiltX) : pitch;
        const endYaw = c.endTiltY !== undefined ? Number(c.endTiltY) : yaw;
        pitch = pitch + (endPitch - pitch) * u;
        yaw = yaw + (endYaw - yaw) * u;
        zx = sx + (ex - sx) * u;
        zy = sy + (ey - sy) * u;
        const z0 = Math.max(0.1, sz);
        const z1 = Math.max(0.1, ez);
        zz = z0 * Math.pow(z1 / z0, u);
        roll = (Number(c.startRoll) || 0) + ((Number(c.endRoll) || 0) - (Number(c.startRoll) || 0)) * u;
      }
      const tf = this.computeCameraTransformWithBounds(cw, ch, zx, zy, zz, roll, clamp);
      return {
        motion: c.motion,
        mode: c.mode || 'static',
        progress: u,
        rawProgress: rawP,
        focalX: zx,
        focalY: zy,
        scale: tf.scale,
        roll: roll,
        translateX: tf.translateX,
        translateY: tf.translateY,
        rotateX: pitch,
        rotateY: yaw,
        transform: tf.transform,
        stage3d: `perspective(1000px) rotateX(${pitch.toFixed(2)}deg) rotateY(${yaw.toFixed(2)}deg)`,
        activeStopIndex: 0,
        isHolding: holding
      };
    }

    const tf = this.computeCameraTransformWithBounds(cw, ch, sx, sy, sz, Number(c.startRoll) || 0, clamp);
    return {
      motion: c.motion || 'static',
      progress: 0,
      rawProgress: 0,
      focalX: sx,
      focalY: sy,
      scale: tf.scale,
      roll: Number(c.startRoll) || 0,
      translateX: tf.translateX,
      translateY: tf.translateY,
      rotateX: 0,
      rotateY: 0,
      transform: tf.transform,
      stage3d: '',
      activeStopIndex: 0,
      isHolding: true
    };
  },

  evaluateCameraStateAtTime(c, timeSec, w, h) {
    const resolvedCam = this.prepareResolvedCameraConfig(c, w, h);
    const resolvedStops = Array.isArray(resolvedCam.stops) ? resolvedCam.stops : [];
    const state = this.evaluateCameraCore(resolvedCam, resolvedStops, timeSec, w, h);
    state.resolvedStops = resolvedStops;
    state.targetMissing = Boolean(resolvedCam.targetMissing);

    if (state.isHolding || !resolvedCam.motion || resolvedCam.motion === 'static') {
      state.velocityX = 0;
      state.velocityY = 0;
      state.speedPxPerSec = 0;
      state.motionAngleDeg = 0;
      return state;
    }

    const delta = 1.0 / 120.0;
    const tPrev = Math.max(0, timeSec - delta);
    const tNext = timeSec + delta;
    const dt = tNext - tPrev;
    if (dt > 1e-6) {
      const prev = this.evaluateCameraCore(resolvedCam, resolvedStops, tPrev, w, h);
      const next = this.evaluateCameraCore(resolvedCam, resolvedStops, tNext, w, h);
      let vx = (next.translateX - prev.translateX) / dt;
      let vy = (next.translateY - prev.translateY) / dt;
      if (resolvedCam.motion === 'perspective-tilt') {
        const cw = Number(w) > 0 ? Number(w) : 1280;
        const ch = Number(h) > 0 ? Number(h) : 720;
        vx += ((next.rotateY - prev.rotateY) / dt) * (cw / 45.0);
        vy -= ((next.rotateX - prev.rotateX) / dt) * (ch / 45.0);
      }
      const speed = Math.hypot(vx, vy);
      state.velocityX = Number(vx.toFixed(2));
      state.velocityY = Number(vy.toFixed(2));
      state.speedPxPerSec = Number(speed.toFixed(2));
      state.motionAngleDeg = speed > 0.5 ? Number((Math.atan2(vy, vx) * (180.0 / Math.PI)).toFixed(2)) : 0;
    } else {
      state.velocityX = 0;
      state.velocityY = 0;
      state.speedPxPerSec = 0;
      state.motionAngleDeg = 0;
    }
    return state;
  },

  evaluateCoordinatedOpticalAtTime(opt, cam, camState, timeSec, canvasW, canvasH) {
    if (!opt || !opt.type || opt.type === 'none') {
      return { type: 'none', mode: 'static', isActive: false, active: false, filterBypass: true, filterAttr: '', blur: 0 };
    }
    const cw = Number(canvasW) > 0 ? Number(canvasW) : 1280;
    const ch = Number(canvasH) > 0 ? Number(canvasH) : 720;
    const c = cam || {};
    const cs = camState || this.evaluateCameraStateAtTime(c, timeSec, cw, ch);
    const camDur = Number(c.camDuration) > 0 ? Number(c.camDuration) : (Number(c.duration) > 0 ? Number(c.duration) : 7.0);
    const camLoop = c.camLoop || c.loop || 'once';
    const coord = opt.coord || {};
    const effOpt = JSON.parse(JSON.stringify(opt));

    // 1. Timing Coordination
    const syncTiming = String(coord.syncTiming || 'none').toLowerCase().trim();
    if (syncTiming === 'camera-move') {
      effOpt.mode = 'animated';
      effOpt.startDelay = Number(c.startDelay) || 0;
      effOpt.focusDur = camDur;
      effOpt.holdStart = Number(c.holdStart) || 0;
      effOpt.holdEnd = Number(c.holdEnd) || 0;
      if (camLoop) effOpt.optLoop = camLoop;
      if (c.easing) effOpt.easing = c.easing;
      else if (c.motion === 'whip-pan') effOpt.easing = 'whip';
    } else if (syncTiming === 'camera-stops') {
      effOpt.mode = 'animated';
      effOpt.startDelay = Number(c.startDelay) || 0;
      if (c.motion === 'multi-stop' && Array.isArray(c.stops) && c.stops.length >= 2) {
        let totalFwd = Math.max(0, Number(c.stops[0].holdDur) || 0);
        for (let i = 1; i < c.stops.length; i++) {
          totalFwd += (Number(c.stops[i].travelDur) > 0 ? Number(c.stops[i].travelDur) : 1.5) + Math.max(0, Number(c.stops[i].holdDur) || 0);
        }
        if (totalFwd > 0) effOpt.focusDur = totalFwd;
      }
    }

    // 2. Focal Space & Target Tracking
    const focalSpace = String(coord.focalSpace || 'viewport').toLowerCase().trim();
    if (focalSpace === 'scene') {
      if (effOpt.type === 'focus-pull') {
        const p0 = this.projectScenePointToViewport(effOpt.focusPosX != null ? effOpt.focusPosX : 50, effOpt.focusPosY != null ? effOpt.focusPosY : 50, cw, ch, cs);
        const p1 = this.projectScenePointToViewport(effOpt.focusEndPosX != null ? effOpt.focusEndPosX : (effOpt.focusPosX != null ? effOpt.focusPosX : 50), effOpt.focusEndPosY != null ? effOpt.focusEndPosY : (effOpt.focusPosY != null ? effOpt.focusPosY : 50), cw, ch, cs);
        effOpt.focusPosX = p0.x; effOpt.focusPosY = p0.y;
        effOpt.focusEndPosX = p1.x; effOpt.focusEndPosY = p1.y;
        if (Array.isArray(effOpt.stops)) {
          effOpt.stops.forEach((st) => {
            const p = this.projectScenePointToViewport(st.posX, st.posY, cw, ch, cs);
            st.posX = p.x; st.posY = p.y;
          });
        }
      } else if (effOpt.type === 'tilt-shift') {
        const p0 = this.projectScenePointToViewport(effOpt.tsPosX != null ? effOpt.tsPosX : 50, effOpt.tsPos != null ? effOpt.tsPos : 50, cw, ch, cs);
        const p1 = this.projectScenePointToViewport(effOpt.tsEndPosX != null ? effOpt.tsEndPosX : (effOpt.tsPosX != null ? effOpt.tsPosX : 50), effOpt.tsEndPos != null ? effOpt.tsEndPos : (effOpt.tsPos != null ? effOpt.tsPos : 50), cw, ch, cs);
        effOpt.tsPosX = p0.x; effOpt.tsPos = p0.y;
        effOpt.tsEndPosX = p1.x; effOpt.tsEndPos = p1.y;
        if (Array.isArray(effOpt.stops)) {
          effOpt.stops.forEach((st) => {
            const p = this.projectScenePointToViewport(st.posX, st.posY, cw, ch, cs);
            st.posX = p.x; st.posY = p.y;
          });
        }
      } else if (effOpt.type === 'vignette') {
        const p0 = this.projectScenePointToViewport(effOpt.vigX != null ? effOpt.vigX : 50, effOpt.vigY != null ? effOpt.vigY : 50, cw, ch, cs);
        const p1 = this.projectScenePointToViewport(effOpt.vigEndX != null ? effOpt.vigEndX : (effOpt.vigX != null ? effOpt.vigX : 50), effOpt.vigEndY != null ? effOpt.vigEndY : (effOpt.vigY != null ? effOpt.vigY : 50), cw, ch, cs);
        effOpt.vigX = p0.x; effOpt.vigY = p0.y;
        effOpt.vigEndX = p1.x; effOpt.vigEndY = p1.y;
      }
    } else if (focalSpace === 'camera-target') {
      let targetSceneX = cs.focalX != null ? cs.focalX : 50;
      let targetSceneY = cs.focalY != null ? cs.focalY : 50;
      const tType = String(coord.trackTargetType || '').toLowerCase().trim();
      const tID = String(coord.trackTargetId || '').trim();
      if (tType && tType !== 'none' && tType !== 'active-camera-stop' && tID) {
        const res = this.resolveCameraTargetPosition(tType, tID, targetSceneX, targetSceneY, cw, ch);
        if (!res.missing) { targetSceneX = res.x; targetSceneY = res.y; }
      } else if (c.motion === 'tracking' && c.trackTargetType && c.trackTargetType !== 'coords') {
        const res = this.resolveCameraTargetPosition(c.trackTargetType, c.trackTargetId, targetSceneX, targetSceneY, cw, ch);
        if (!res.missing) { targetSceneX = res.x; targetSceneY = res.y; }
      }
      const vp = this.projectScenePointToViewport(targetSceneX, targetSceneY, cw, ch, cs);
      if (effOpt.type === 'focus-pull') {
        effOpt.focusPosX = vp.x; effOpt.focusPosY = vp.y;
        effOpt.focusEndPosX = vp.x; effOpt.focusEndPosY = vp.y;
        if (Array.isArray(effOpt.stops)) effOpt.stops.forEach((st) => { st.posX = vp.x; st.posY = vp.y; });
      } else if (effOpt.type === 'tilt-shift') {
        effOpt.tsPosX = vp.x; effOpt.tsPos = vp.y;
        effOpt.tsEndPosX = vp.x; effOpt.tsEndPos = vp.y;
        if (Array.isArray(effOpt.stops)) effOpt.stops.forEach((st) => { st.posX = vp.x; st.posY = vp.y; });
      } else if (effOpt.type === 'vignette') {
        effOpt.vigX = vp.x; effOpt.vigY = vp.y;
        effOpt.vigEndX = vp.x; effOpt.vigEndY = vp.y;
      }
    }

    const st = this.evaluateOpticalAtTime(effOpt, timeSec, camDur, camLoop, cw, ch);

    // 3. Velocity-Linked Blur / Chromatic Aberration
    if (coord.velocityLink) {
      const gain = Number(coord.velocityGain) > 0 ? Number(coord.velocityGain) : 1.0;
      const refDim = Math.max(320.0, Math.hypot(cw, ch));
      const normSpeed = (Number(cs.speedPxPerSec) || 0) / refDim;
      const isMoving = !cs.isHolding && (Number(cs.speedPxPerSec) || 0) >= 1.0;

      if (effOpt.type === 'motion-blur') {
        const peakBlur = Math.max(Number(effOpt.mbInt) || 0, Number(effOpt.mbEndInt) || 0) || 18.0;
        const velBlur = isMoving ? Math.min(50.0, normSpeed * peakBlur * gain * 1.35) : 0;
        const ang = (coord.autoDirection && isMoving) ? Number(cs.motionAngleDeg || 0) : st.mbAngle;
        const cx = (cw * 0.5).toFixed(2);
        const cy = (ch * 0.5).toFixed(2);
        st.blur = Number(velBlur.toFixed(2));
        st.blurX = st.blur;
        st.blurY = 0;
        st.mbAngle = Number(ang.toFixed(2));
        st.angle = st.mbAngle;
        st.mbOuterRotate = `rotate(${st.mbAngle.toFixed(2)}, ${cx}, ${cy})`;
        st.mbInnerRotate = `rotate(${(-st.mbAngle).toFixed(2)}, ${cx}, ${cy})`;
        st.filterBypass = st.blur < 0.05;
        st.filterAttr = st.filterBypass ? '' : 'filter="url(#opt-mb-blur)"';
      } else if (effOpt.type === 'chromatic-aberration') {
        const peakOff = Math.max(Number(effOpt.caOffset) || 0, Number(effOpt.caEndOffset) || 0) || 10.0;
        const velOff = isMoving ? Math.min(40.0, normSpeed * peakOff * gain * 1.35) : 0;
        const ang = (coord.autoDirection && isMoving) ? Number(cs.motionAngleDeg || 0) : st.caAngle;
        const rad = ang * (Math.PI / 180.0);
        st.caOffset = Number(velOff.toFixed(2));
        st.caAngle = Number(ang.toFixed(2));
        st.angle = st.caAngle;
        st.caDx = Number((velOff * Math.cos(rad)).toFixed(2));
        st.caDy = Number((velOff * Math.sin(rad)).toFixed(2));
        st.filterBypass = st.caOffset < 0.05;
        st.filterAttr = st.filterBypass ? '' : 'filter="url(#opt-chroma)"';
      }
    }
    return st;
  },

  buildSampledCameraCSS(c, w, h, numSteps = 32) {
    const delay = Math.max(0, Number(c.startDelay) || 0);
    const dur = Math.max(0.1, Number(c.camDuration) || Number(c.duration) || 7.0);
    const h0 = Math.max(0, Number(c.holdStart) || 0);
    const h1 = Math.max(0, Number(c.holdEnd) || 0);
    const loopMode = String(c.camLoop || c.loop || 'once').toLowerCase().trim() || 'once';
    let passSpan = h0 + dur + h1;
    if (c.motion === 'multi-stop' && Array.isArray(c.stops) && c.stops.length >= 2) {
      passSpan = Math.max(0, Number(c.stops[0].holdDur) || 0);
      for (let i = 1; i < c.stops.length; i++) {
        passSpan += (Number(c.stops[i].travelDur) > 0 ? Number(c.stops[i].travelDur) : 1.5) + Math.max(0, Number(c.stops[i].holdDur) || 0);
      }
    }
    if (passSpan <= 0) passSpan = 7.0;
    const iterRule = loopMode === 'once'
      ? '1 normal forwards'
      : (loopMode === 'pingpong' ? 'infinite alternate' : 'infinite normal');
    const delayRule = delay > 0 ? ` ${delay.toFixed(3)}s` : '';

    let rigKeyframes = '';
    let stage3dKeyframes = '';
    const isPersp = c.motion === 'perspective-tilt';
    for (let i = 0; i <= numSteps; i++) {
      const pct = ((i / numSteps) * 100).toFixed(2);
      const t = delay + (i / numSteps) * passSpan;
      const st = this.evaluateCameraStateAtTime(c, t, w, h);
      rigKeyframes += `          ${pct}% { transform: ${st.transform}; }\n`;
      if (isPersp && st.stage3d) {
        stage3dKeyframes += `          ${pct}% { transform: ${st.stage3d}; }\n`;
      }
    }
    let css = `
        @keyframes camUnifiedMove {
${rigKeyframes}        }
        .camera-rig {
          transform-origin: 0px 0px;
          will-change: transform;
          animation: camUnifiedMove ${passSpan.toFixed(3)}s linear${delayRule} ${iterRule};
        }`;
    if (isPersp && stage3dKeyframes) {
      css += `
        @keyframes camStage3DMove {
${stage3dKeyframes}        }
        .camera-stage-3d {
          transform-origin: ${w / 2}px ${h / 2}px;
          will-change: transform;
          animation: camStage3DMove ${passSpan.toFixed(3)}s linear${delayRule} ${iterRule};
        }`;
    }
    return css;
  }
};