/*
 * CCBox experimental Windows browser surface. Based on noVNC Display.
 * Licensed under MPL 2.0 (see LICENSE.txt).
 */
import CageBrowserDisplay from './cage-browser-display.js';

// Device loss is sticky for the lifetime of this workbench page. Reconnecting
// the RFB stream on a fresh 2D canvas obtains a new full framebuffer.
let disabled = false;
export function browserDisplay(canvas, fail, requested) {
    if (requested === true && !disabled) {
        let gl;
        try {
            gl = canvas.getContext('webgl2', {
                alpha: false, antialias: false, depth: false, stencil: false,
                preserveDrawingBuffer: true, failIfMajorPerformanceCaveat: true,
            });
            if (gl) return new DirectDisplay(canvas, fail, gl);
        } catch (error) {
            if (gl) {
                disabled = true;
                gl.getExtension('WEBGL_lose_context')?.loseContext();
                // The canvas is now bound to WebGL. RFB's normal retry creates
                // a new element and uses the buffered path.
                throw error;
            }
        }
    }
    return new CageBrowserDisplay(canvas, fail);
}

function pipeline(gl) {
    const program = gl.createProgram();
    function attach(type, source) {
        const shader = gl.createShader(type);
        gl.shaderSource(shader, source);
        gl.compileShader(shader);
        gl.attachShader(program, shader);
        gl.deleteShader(shader);
    }
    attach(gl.VERTEX_SHADER, `#version 300 es
        uniform vec4 crop;
        out vec2 uv;
        void main() {
            vec2 p = vec2((gl_VertexID << 1) & 2, gl_VertexID & 2);
            uv = crop.xy + p * crop.zw;
            gl_Position = vec4(p * 2.0 - 1.0, 0.0, 1.0);
        }`);
    attach(gl.FRAGMENT_SHADER, `#version 300 es
        precision highp float;
        uniform sampler2D pixels;
        in vec2 uv;
        out vec4 color;
        void main() { color = texture(pixels, uv); }`);
    gl.linkProgram(program);
    if (!gl.getProgramParameter(program, gl.LINK_STATUS)) throw Error('Display pipeline unavailable');
    gl.useProgram(program);
    return program;
}

class DirectDisplay extends CageBrowserDisplay {
    constructor(canvas, fail, gl) {
        super(canvas, fail, gl);
        this.gl = gl;
        this.limit = Math.min(gl.getParameter(gl.MAX_TEXTURE_SIZE), ...gl.getParameter(gl.MAX_VIEWPORT_DIMS));
        this.program = pipeline(gl);
        this.crop = gl.getUniformLocation(this.program, 'crop');
        this.texture = gl.createTexture();
        gl.bindTexture(gl.TEXTURE_2D, this.texture);
        for (const key of [gl.TEXTURE_MAG_FILTER, gl.TEXTURE_MIN_FILTER])
            gl.texParameteri(gl.TEXTURE_2D, key, gl.NEAREST);
        for (const key of [gl.TEXTURE_WRAP_S, gl.TEXTURE_WRAP_T])
            gl.texParameteri(gl.TEXTURE_2D, key, gl.CLAMP_TO_EDGE);
        gl.blendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA);
        gl.disable(gl.DITHER);
        if (gl.getError() !== gl.NO_ERROR) throw Error('Display initialization failed');
        this.lost = () => {
            if (this._disposed || this.failed) return;
            this.failed = disabled = true;
            queueMicrotask(() => { if (!this._disposed) fail(); });
        };
        canvas.addEventListener('webglcontextlost', this.lost);
    }

    // A texture is scratch space for one decoded rectangle or overlapping
    // CopyRect. The preserved drawing buffer itself is the visible framebuffer.
    paint(x, y, w, h, u, v, du, dv, blend = false) {
        const gl = this.gl;
        if (this.failed || this._disposed) return;
        gl.viewport(x, this.height - y - h, w, h);
        gl.uniform4f(this.crop, u, v, du, dv);
        if (blend) gl.enable(gl.BLEND);
        gl.drawArrays(gl.TRIANGLES, 0, 3);
        if (blend) gl.disable(gl.BLEND);
    }

    resize(w, h) {
        if (this.failed || this._disposed || (this.width === w && this.height === h)) return;
        if (w > this.limit || h > this.limit || w*h > 12000000 || w < 1 || h < 1) return this.lost();
        const gl = this.gl;
        const oldW = this.width, oldH = this.height;
        if (oldW && oldH) gl.copyTexImage2D(gl.TEXTURE_2D, 0, gl.RGB, 0, 0, oldW, oldH, 0);
        this._target.width = this._fbWidth = this._viewportLoc.w = w;
        this._target.height = this._fbHeight = this._viewportLoc.h = h;
        // Preserve the exact top-left overlap. CLAMP_TO_EDGE fills any
        // newly exposed strip until the next full update.
        if (oldW && oldH) this.paint(0, 0, w, h, 0, 1-h/oldH, w/oldW, h/oldH);
        if (gl.drawingBufferWidth !== w || gl.drawingBufferHeight !== h || gl.getError() !== gl.NO_ERROR)
            this.lost();
    }

    fillRect(x, y, w, h, color, queued) {
        if (!queued && this.pending()) return super.fillRect(x, y, w, h, color);
        const gl = this.gl;
        gl.enable(gl.SCISSOR_TEST);
        gl.scissor(x, this.height-y-h, w, h);
        gl.clearColor(color[0]/255, color[1]/255, color[2]/255, 1);
        gl.clear(gl.COLOR_BUFFER_BIT);
        gl.disable(gl.SCISSOR_TEST);
    }

    copyImage(sx, sy, x, y, w, h, queued) {
        if (!queued && this.pending()) return super.copyImage(sx, sy, x, y, w, h);
        const gl = this.gl;
        gl.copyTexImage2D(gl.TEXTURE_2D, 0, gl.RGB, sx, this.height-sy-h, w, h, 0);
        this.paint(x, y, w, h, 0, 0, 1, 1);
    }

    blitImage(x, y, w, h, arr, offset, queued) {
        if (!queued && this.pending()) return super.blitImage(x, y, w, h, arr, offset);
        const gl = this.gl;
        const pixels = new Uint8Array(arr.buffer, arr.byteOffset + offset, w*h*4);
        gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, w, h, 0, gl.RGBA, gl.UNSIGNED_BYTE, pixels);
        this.paint(x, y, w, h, 0, 1, 1, -1);
    }

    drawImage(img, ...args) {
        const gl = this.gl;
        const w = img.displayWidth ?? img.width, h = img.displayHeight ?? img.height;
        const [sx, sy, sw, sh, x, y, dw, dh] = args.length === 2 ?
            [0, 0, w, h, ...args, w, h] : args;
        if (w > this.limit || h > this.limit || w*h > 12000000) return this.lost();
        try {
            gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, img);
            this.paint(x, y, dw, dh, sx/w, (sy+sh)/h, sw/w, -sh/h, true);
        } catch { this.lost(); }
    }

    flip(queued) {
        if (!queued && this.pending()) return this._renderQPush({type:'flip'});
        if (this.gl.getError() !== this.gl.NO_ERROR) this.lost();
    }

    getImageData() {
        const canvas = document.createElement('canvas');
        canvas.width = this.width;
        canvas.height = this.height;
        const ctx = canvas.getContext('2d');
        ctx.drawImage(this._target, 0, 0);
        try { return ctx.getImageData(0, 0, this.width, this.height); }
        finally { canvas.width = canvas.height = 0; }
    }

    dispose() {
        if (this._disposed) return;
        this._target.removeEventListener('webglcontextlost', this.lost);
        this.gl.deleteTexture(this.texture);
        this.gl.deleteProgram(this.program);
        super.dispose();
        this.gl.getExtension('WEBGL_lose_context')?.loseContext();
    }
}
