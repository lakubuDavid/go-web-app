document.addEventListener('alpine:init', () => {
  Alpine.data('carApp', () => ({
    route: 'app',
    cars: [],
    loading: true,
    error: '',
    message: '',
    user: null,
    authMode: 'signin',
    authBusy: false,
    authError: '',
    authForm: { email: '', name: '', password: '' },
    forgotEmail: '',
    showForm: false,
    editingId: null,
    saving: false,
    uploadingImage: false,
    formError: '',
    carForm: emptyCarForm(),
    search: '',
    verifying: false,
    verifyDone: false,
    verifyError: '',
    resetPassword: '',
    resetting: false,
    resetDone: '',
    resetError: '',

    async init() {
      this.route = currentRoute();
      await this.ensureCsrf();
      if (this.route === 'verify') {
        this.verifying = true;
        await this.verifyEmail();
        return;
      }
      if (this.route === 'reset') {
        return;
      }
      await Promise.all([this.loadCars(), this.loadSession()]);
    },

    get filteredCars() {
      const term = this.search.trim().toLowerCase();
      if (!term) {
        return this.cars;
      }
      return this.cars.filter((car) => {
        const haystack = [car.make, car.model, String(car.year), car.description].join(' ').toLowerCase();
        return haystack.includes(term);
      });
    },

    async ensureCsrf() {
      if (readCookie('csrf')) {
        return;
      }
      try {
        await this.api('/auth/csrf');
      } catch {
        // CSRF is optional in custom auth setups.
      }
    },

    async api(path, options = {}) {
      const init = { credentials: 'same-origin', ...options };
      const method = (init.method || 'GET').toUpperCase();
      if (!['GET', 'HEAD', 'OPTIONS'].includes(method)) {
        const token = readCookie('csrf');
        if (token) {
          init.headers = { 'X-CSRF-Token': token, ...(init.headers || {}) };
        }
      }
      if (init.body !== undefined && typeof init.body !== 'string' && !(init.body instanceof FormData)) {
        init.headers = { 'Content-Type': 'application/json', ...(init.headers || {}) };
        init.body = JSON.stringify(init.body);
      }
      const response = await fetch(path, init);
      if (response.status === 204) {
        return null;
      }
      const text = await response.text();
      let data = null;
      try {
        data = text ? JSON.parse(text) : null;
      } catch {
        data = null;
      }
      if (!response.ok) {
        const firstError = data && Array.isArray(data.errors) && data.errors[0] ? data.errors[0].message : '';
        const message = (data && (data.detail || firstError || data.title)) || response.statusText || 'Request failed';
        const err = new Error(message);
        err.status = response.status;
        throw err;
      }
      return data;
    },

    async loadCars() {
      this.loading = true;
      this.error = '';
      try {
        const data = await this.api('/api/cars?limit=100');
        this.cars = (data && data.cars) || [];
      } catch (err) {
        this.error = err.message || 'Could not load listings.';
      } finally {
        this.loading = false;
      }
    },

    async loadSession() {
      try {
        const data = await this.api('/auth/session');
        this.user = data && data.user ? data.user : null;
      } catch {
        this.user = null;
      }
    },

    setAuthMode(mode) {
      this.authMode = mode;
      this.authError = '';
      this.message = '';
    },

    async submitAuth() {
      this.authBusy = true;
      this.authError = '';
      this.message = '';
      try {
        if (this.authMode === 'signup') {
          await this.api('/auth/sign-up', {
            method: 'POST',
            body: { email: this.authForm.email, name: this.authForm.name, password: this.authForm.password },
          });
          await this.loadSession();
          this.authForm.password = '';
          if (this.user) {
            this.message = 'Account created and signed in.';
          } else {
            this.authMode = 'signin';
            this.message = 'Account created. Verify your email, then sign in.';
          }
        } else {
          const data = await this.api('/auth/sign-in', {
            method: 'POST',
            body: { email: this.authForm.email, password: this.authForm.password },
          });
          this.user = data && data.user ? data.user : null;
          this.authForm.password = '';
          this.message = 'Signed in.';
        }
        await this.loadCars();
      } catch (err) {
        this.authError = err.message || 'Could not complete sign in.';
      } finally {
        this.authBusy = false;
      }
    },

    async submitForgot() {
      this.authBusy = true;
      this.authError = '';
      try {
        await this.api('/auth/forgot-password', {
          method: 'POST',
          body: { email: this.forgotEmail },
        });
        this.message = 'If that email is registered, a reset link has been sent.';
        this.forgotEmail = '';
        this.authMode = 'signin';
      } catch (err) {
        this.authError = err.message || 'Could not send the reset link.';
      } finally {
        this.authBusy = false;
      }
    },

    async signOut() {
      try {
        await this.api('/auth/sign-out', { method: 'POST' });
      } catch {
        // Clear the local state even if the revoke call failed.
      }
      this.user = null;
      this.showForm = false;
      this.message = 'Signed out.';
      await this.loadCars();
    },

    openCreate() {
      this.editingId = null;
      this.carForm = emptyCarForm();
      this.formError = '';
      this.showForm = true;
      this.focusForm();
    },

    editCar(car) {
      if (!this.canManage(car)) {
        return;
      }
      this.editingId = car.id;
      this.carForm = {
        make: car.make,
        model: car.model,
        year: car.year,
        price: car.price,
        mileage: car.mileage,
        description: car.description,
        imageUrl: car.imageUrl || '',
      };
      this.formError = '';
      this.showForm = true;
      this.focusForm();
    },

    canManage(car) {
      return Boolean(this.user && (this.user.role === 'admin' || car.sellerId === this.user.id));
    },

    closeForm() {
      this.showForm = false;
      this.editingId = null;
      this.formError = '';
    },

    focusForm() {
      this.$nextTick(() => {
        const panel = document.getElementById('car-form');
        if (!panel) {
          return;
        }
        const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
        panel.scrollIntoView({ behavior: reduceMotion ? 'auto' : 'smooth', block: 'start' });
      });
    },

    async uploadImage(event) {
      const input = event.target;
      const file = input.files && input.files[0];
      if (!file) {
        return;
      }
      this.uploadingImage = true;
      this.formError = '';
      try {
        const body = new FormData();
        body.append('file', file);
        const data = await this.api('/api/uploads', { method: 'POST', body });
        this.carForm.imageUrl = data.file.url;
      } catch (err) {
        if (err.status === 404) {
          this.formError = 'File uploads are disabled.';
        } else {
          this.formError = err.message || 'Could not upload the photo.';
        }
      } finally {
        this.uploadingImage = false;
        input.value = '';
      }
    },

    removeImage() {
      this.carForm.imageUrl = '';
    },

    async saveCar() {
      const payload = {
        make: this.carForm.make.trim(),
        model: this.carForm.model.trim(),
        year: Number(this.carForm.year),
        price: Number(this.carForm.price),
        mileage: Number(this.carForm.mileage || 0),
        description: this.carForm.description.trim(),
        imageUrl: this.carForm.imageUrl || '',
      };
      const validNumbers =
        Number.isInteger(payload.year) && payload.year >= 1900 && payload.year <= 2100 &&
        Number.isFinite(payload.price) && payload.price >= 0 &&
        Number.isInteger(payload.mileage) && payload.mileage >= 0;
      if (!payload.make || !payload.model || !validNumbers) {
        this.formError = 'Enter a make, model, and valid year, price, and mileage.';
        return;
      }

      this.saving = true;
      this.formError = '';
      try {
        if (this.editingId) {
          await this.api(`/api/cars/${encodeURIComponent(this.editingId)}`, { method: 'PUT', body: payload });
          this.message = 'Listing updated.';
        } else {
          await this.api('/api/cars', { method: 'POST', body: payload });
          this.message = 'Listing created.';
        }
        this.showForm = false;
        this.editingId = null;
        await this.loadCars();
      } catch (err) {
        if (err.status === 401) {
          this.user = null;
          this.authMode = 'signin';
          this.showForm = false;
          this.editingId = null;
          this.authError = 'Please sign in again to save listings.';
        } else if (err.status === 403) {
          this.formError = 'You can only edit your own listings.';
        } else {
          this.formError = err.message || 'Could not save the listing.';
        }
      } finally {
        this.saving = false;
      }
    },

    async deleteCar(car) {
      if (!this.canManage(car) || !window.confirm(`Delete ${car.make} ${car.model}?`)) {
        return;
      }
      this.error = '';
      try {
        await this.api(`/api/cars/${encodeURIComponent(car.id)}`, { method: 'DELETE' });
        this.message = 'Listing deleted.';
        await this.loadCars();
      } catch (err) {
        if (err.status === 401) {
          this.user = null;
          this.error = 'Please sign in again to delete listings.';
        } else if (err.status === 403) {
          this.error = 'You can only delete your own listings.';
        } else {
          this.error = err.message || 'Could not delete the listing.';
        }
      }
    },

    async verifyEmail() {
      const token = new URLSearchParams(window.location.search).get('token') || '';
      if (!token) {
        this.verifyError = 'Missing verification token.';
        this.verifying = false;
        return;
      }
      try {
        await this.api('/auth/verify-email', { method: 'POST', body: { token } });
        this.verifyDone = true;
      } catch (err) {
        this.verifyError = err.message || 'Could not verify the email.';
      } finally {
        this.verifying = false;
      }
    },

    async submitReset() {
      this.resetError = '';
      this.resetDone = '';
      const token = new URLSearchParams(window.location.search).get('token') || '';
      if (!token) {
        this.resetError = 'Missing reset token.';
        return;
      }
      if (this.resetPassword.length < 8) {
        this.resetError = 'Use a longer password.';
        return;
      }
      this.resetting = true;
      try {
        await this.api('/auth/reset-password', {
          method: 'POST',
          body: { token, password: this.resetPassword },
        });
        this.resetPassword = '';
        this.resetDone = 'Password updated. You can now sign in.';
      } catch (err) {
        this.resetError = err.message || 'Could not reset the password.';
      } finally {
        this.resetting = false;
      }
    },

    async goHome(mode) {
      window.history.replaceState({}, '', '/');
      this.route = 'app';
      this.verifyError = '';
      this.verifyDone = false;
      this.resetError = '';
      this.resetDone = '';
      if (mode) {
        this.authMode = mode;
      }
      await Promise.all([this.loadCars(), this.loadSession()]);
    },

    formatPrice(value) {
      return new Intl.NumberFormat('en-US', {
        style: 'currency',
        currency: 'USD',
        maximumFractionDigits: 0,
      }).format(Number(value) || 0);
    },

    formatMiles(value) {
      return `${Number(value || 0).toLocaleString('en-US')} mi`;
    },
  }));
});

function emptyCarForm() {
  return {
    make: '',
    model: '',
    year: new Date().getFullYear(),
    price: 0,
    mileage: 0,
    description: '',
    imageUrl: '',
  };
}

function readCookie(name) {
  const prefix = `${name}=`;
  for (const part of document.cookie.split(';')) {
    const entry = part.trim();
    if (entry.startsWith(prefix)) {
      return decodeURIComponent(entry.slice(prefix.length));
    }
  }
  return '';
}

function currentRoute() {
  const path = window.location.pathname.replace(/\/+$/, '') || '/';
  if (path === '/verify-email') {
    return 'verify';
  }
  if (path === '/reset-password') {
    return 'reset';
  }
  return 'app';
}
