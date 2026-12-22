import reactHooks from 'eslint-plugin-react-hooks'
import tseslint from 'typescript-eslint'

export default tseslint.config(
  { ignores: ['dist'] },
  ...tseslint.configs.strict,
  { files: ['**/*.{ts,tsx}'], ...reactHooks.configs.flat.recommended },
)
