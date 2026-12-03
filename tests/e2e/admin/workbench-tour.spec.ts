import { test, expect, chooseOption, searchList } from './support/fixtures';
import { adminPass, adminURL, adminUser } from './support/env';

test.skip(process.env.ADMIN_E2E_TOUR !== '1', 'Set ADMIN_E2E_TOUR=1 to record the workbench feature tour');

test.use({
  video: { mode: 'on', size: { width: 1440, height: 900 } },
  viewport: { width: 1440, height: 900 },
});

test.describe('workbench feature tour', () => {
  test('walks through the redesigned Gosaz admin workbench end-to-end', async ({ page, api, tag }) => {
    const inactiveCat = await api.createCategory(tag, {
      n: '-1',
      name: `${tag} Dormant`,
      is_active: false,
      sort_order: 1,
    });
    await api.createCategory(tag, {
      n: '-2',
      name: `${tag} Featured`,
      is_active: true,
      sort_order: 2,
    });

    // 1. Login page
    await page.goto(adminURL('/login'));
    await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible();
    await page.waitForTimeout(800);
    await page.getByTestId('username-input').fill(adminUser);
    await page.getByTestId('password-input').fill(adminPass);
    await page.waitForTimeout(600);
    await page.getByTestId('login-button').click();

    // 2. Dashboard
    await expect(page).toHaveURL(new RegExp(`${adminURL('/')}$`));
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    await expect(page.getByRole('region', { name: 'Recent activity' })).toBeVisible();
    await page.waitForTimeout(900);

    // 3. Command palette
    await expect(page.getByTestId('nav-categories')).toBeVisible();
    await page.keyboard.press('ControlOrMeta+k');
    const palette = page.getByRole('dialog', { name: 'Global search' });
    await expect(palette).toBeVisible();
    await page.waitForTimeout(700);
    const searchInput = page.getByTestId('global-search-input');
    await searchInput.fill('Categories');
    await expect(palette.getByText('Categories')).toBeVisible();
    await page.waitForTimeout(700);
    await searchInput.press('Enter');
    await expect(page).toHaveURL(new RegExp(`${adminURL('/categories')}$`));
    await page.waitForTimeout(800);

    // 4. List with filter chips, inspector, and confirmed bulk action
    await expect(page.getByTestId('view-tab-all')).toBeVisible();
    await searchList(page, tag, 2);
    await page.waitForTimeout(600);

    await page.getByTestId('filter-button').click();
    await chooseOption(page, 'filter-is_active', 'No');
    await page.getByTestId('close-filters').click();
    await expect(page.getByTestId('filter-chip-is_active')).toBeVisible();
    await page.waitForTimeout(800);
    await page.getByTestId('remove-filter-is_active').click();
    await expect(page.getByTestId('pagination-status')).toContainText('of 2');
    await page.waitForTimeout(600);

    await page.getByTestId('search-input').blur();
    await page.keyboard.press('j');
    await page.keyboard.press('Enter');
    const inspector = page.getByTestId('record-inspector');
    await expect(inspector).toBeVisible();
    await expect(page).toHaveURL(/[?&]open=\d+/);
    await page.waitForTimeout(900);
    await page.keyboard.press('Escape');
    await expect(inspector).toHaveCount(0);
    await page.waitForTimeout(600);

    await page.getByTestId(`select-${inactiveCat.id}`).check();
    await expect(page.getByTestId('bulk-toolbar')).toContainText('1 selected');
    await page.waitForTimeout(700);
    await page.getByTestId('bulk-action-activate').click();
    await expect(page.getByTestId('bulk-action-dialog')).toBeVisible();
    await page.waitForTimeout(700);
    await page.getByTestId('bulk-action-dialog-confirm').click();
    await expect(page.getByTestId('bulk-toolbar')).toHaveCount(0);
    await page.waitForTimeout(800);

    // 5. Record edit + save with Ctrl+S
    await page.getByTestId(`edit-${inactiveCat.id}`).click();
    await expect(page).toHaveURL(new RegExp(`${adminURL(`/categories/${inactiveCat.id}`)}$`));
    await expect(page.getByRole('navigation', { name: 'Record sections' })).toBeVisible();
    await page.waitForTimeout(800);

    const updatedName = `${tag} Dormant Updated`;
    await page.locator('#name').fill(updatedName);
    await expect(page.getByTestId('edited-tag-name')).toHaveText('Edited');
    await expect(page.getByTestId('record-save-bar')).toBeVisible();
    await page.waitForTimeout(800);

    await page.keyboard.press('ControlOrMeta+s');
    await expect(page.getByText('Category updated successfully')).toBeVisible();
    await expect(page).toHaveURL(new RegExp(`${adminURL('/categories')}$`));
    await page.waitForTimeout(700);

    // 6. History on record page
    await page.goto(adminURL(`/categories/${inactiveCat.id}`));
    const historySection = page.locator('#section-history');
    await historySection.scrollIntoViewIfNeeded();
    await expect(historySection).toContainText(`${tag} Dormant`);
    await expect(historySection).toContainText(updatedName);
    await page.waitForTimeout(900);

    // 7. Activity page
    await page.getByTestId('nav-activity').click();
    await expect(page).toHaveURL(new RegExp(`${adminURL('/activity')}$`));
    await expect(page.locator('li', { hasText: updatedName }).first()).toBeVisible();
    await page.waitForTimeout(700);
    await page.getByTestId('activity-model-filter').selectOption('categories');
    await expect(page.locator('li', { hasText: updatedName }).first()).toBeVisible();
    await page.waitForTimeout(900);

    // 8. Schema explorer
    await page.getByTestId('nav-schema').click();
    await expect(page).toHaveURL(new RegExp(`${adminURL('/registry')}`));
    await expect(page.getByTestId('schema-fields-panel')).toBeVisible();
    await expect(page.getByRole('region', { name: 'Your permissions' })).toBeVisible();
    const schemaNav = page.getByRole('navigation', { name: 'Models' });
    await schemaNav.getByLabel('Filter models').fill('cat');
    await schemaNav.getByRole('button', { name: /Categories/i }).click();
    await expect(page).toHaveURL(/[?&]model=categories/);
    await page.waitForTimeout(900);

    // 9. Dark theme + compact density
    const isDark = await page.locator('html').evaluate((el) => el.classList.contains('dark'));
    if (!isDark) {
      await page.getByTestId('theme-toggle').click();
    }
    await expect(page.locator('html')).toHaveClass(/(^|\s)dark(\s|$)/);
    await page.waitForTimeout(700);

    await page.getByTestId('density-toggle').click();
    await expect(page.locator('html')).toHaveAttribute('data-density', 'compact');
    await page.waitForTimeout(700);

    // 10. Theme customizer
    await page.getByTestId('theme-settings-trigger').click();
    const customizer = page.getByTestId('theme-settings');
    await expect(customizer).toBeVisible();
    await page.waitForTimeout(700);
    await page.getByTestId('radius-0.3').click();
    await page.waitForTimeout(700);
    await customizer.getByRole('button', { name: 'Close theme settings' }).click();
    await expect(customizer).toHaveCount(0);
    await page.waitForTimeout(700);

    // 11. Logout
    await page.getByTestId('logout-button').click();
    await expect(page).toHaveURL(new RegExp(`${adminURL('/login')}$`));
    await page.waitForTimeout(800);
  });
});
