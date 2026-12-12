<script setup lang="ts">
import { AlertCircle, Loader2, MessageSquare } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useAuth } from '@/composables/useAuth'
import { ApiError } from '@/types/api'

type AuthMode = 'login' | 'register'

const mode = ref<AuthMode>('login')
const username = ref('')
const name = ref('')
const email = ref('')
const password = ref('')

const { loginMutation, registerMutation } = useAuth()

const activeMutation = computed(() =>
  mode.value === 'login' ? loginMutation : registerMutation,
)

const isSubmitting = computed(() => activeMutation.value.isPending.value)

const errorMessage = computed(() => {
  const err = activeMutation.value.error.value
  if (!err) {
    return null
  }
  return err.message
})

const fieldErrors = computed(() => {
  const err = activeMutation.value.error.value
  if (err instanceof ApiError) {
    return err.fieldErrors
  }
  return []
})

function switchMode(next: AuthMode): void {
  mode.value = next
  loginMutation.reset()
  registerMutation.reset()
}

async function handleSubmit(): Promise<void> {
  if (mode.value === 'login') {
    await loginMutation.mutateAsync({
      username: username.value.trim(),
      password: password.value,
    })
  }
  else {
    await registerMutation.mutateAsync({
      username: username.value.trim(),
      name: name.value.trim() || undefined,
      email: email.value.trim(),
      password: password.value,
    })
  }
}
</script>

<template>
  <div class="flex min-h-screen items-center justify-center bg-muted/30 p-4">
    <div class="w-full max-w-sm space-y-6 rounded-xl border bg-card p-6 shadow-xs">
      <!-- Brand Header -->
      <div class="flex flex-col items-center gap-2 text-center">
        <div class="flex size-10 items-center justify-center rounded-lg bg-primary text-primary-foreground">
          <MessageSquare class="size-5" />
        </div>
        <h1 class="text-lg font-semibold tracking-tight">Chat System</h1>
        <p class="text-xs text-muted-foreground">
          {{ mode === 'login' ? 'Sign in to your account to continue' : 'Create a new account to start chatting' }}
        </p>
      </div>

      <!-- Mode Switcher -->
      <div class="grid grid-cols-2 gap-1 rounded-lg bg-muted p-1">
        <button
          type="button"
          class="rounded-md py-1.5 text-xs font-medium transition-colors cursor-pointer"
          :class="
            mode === 'login'
              ? 'bg-background text-foreground shadow-xs'
              : 'text-muted-foreground hover:text-foreground'
          "
          @click="switchMode('login')"
        >
          Sign In
        </button>
        <button
          type="button"
          class="rounded-md py-1.5 text-xs font-medium transition-colors cursor-pointer"
          :class="
            mode === 'register'
              ? 'bg-background text-foreground shadow-xs'
              : 'text-muted-foreground hover:text-foreground'
          "
          @click="switchMode('register')"
        >
          Register
        </button>
      </div>

      <!-- Error Alert -->
      <div
        v-if="errorMessage"
        class="space-y-1 rounded-lg border border-destructive/30 bg-destructive/10 p-3 text-xs text-destructive"
        role="alert"
      >
        <div class="flex items-center gap-1.5 font-medium">
          <AlertCircle class="size-3.5 shrink-0" />
          <span>{{ errorMessage }}</span>
        </div>
        <ul v-if="fieldErrors.length > 0" class="list-disc pl-5 text-[11px]">
          <li v-for="fe in fieldErrors" :key="`${fe.field}-${fe.tag}`">
            <span class="font-medium">{{ fe.field }}</span>: {{ fe.message }}
          </li>
        </ul>
      </div>

      <!-- Form -->
      <form class="space-y-3.5" @submit.prevent="handleSubmit">
        <label class="block space-y-1">
          <span class="text-xs font-medium">Username</span>
          <Input
            v-model="username"
            type="text"
            autocomplete="username"
            placeholder="johndoe"
            minlength="3"
            maxlength="50"
            required
          />
        </label>

        <label v-if="mode === 'register'" class="block space-y-1">
          <span class="text-xs font-medium">
            Display name <span class="font-normal text-muted-foreground">(optional)</span>
          </span>
          <Input
            v-model="name"
            type="text"
            autocomplete="name"
            placeholder="John Doe"
            maxlength="100"
          />
        </label>

        <label v-if="mode === 'register'" class="block space-y-1">
          <span class="text-xs font-medium">Email</span>
          <Input
            v-model="email"
            type="email"
            autocomplete="email"
            placeholder="john@example.com"
            maxlength="255"
            required
          />
        </label>

        <label class="block space-y-1">
          <span class="text-xs font-medium">Password</span>
          <Input
            v-model="password"
            type="password"
            :autocomplete="mode === 'login' ? 'current-password' : 'new-password'"
            placeholder="••••••••"
            :minlength="mode === 'register' ? 6 : 1"
            maxlength="72"
            required
          />
        </label>

        <Button type="submit" class="w-full" :disabled="isSubmitting">
          <Loader2 v-if="isSubmitting" class="size-4 animate-spin" />
          <span>{{ mode === 'login' ? 'Sign In' : 'Create Account' }}</span>
        </Button>
      </form>
    </div>
  </div>
</template>
