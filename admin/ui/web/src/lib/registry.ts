import React from 'react';

export interface UIComponentProps {
  [key: string]: any;
}

class UIComponentRegistry {
  private components: Map<string, React.ComponentType<any>> = new Map();

  /**
   * Registers a UI component that can be used or overridden globally.
   */
  register(name: string, component: React.ComponentType<any>) {
    this.components.set(name, component);
  }

  /**
   * Retrieves a registered component by its unique name.
   */
  get<T = any>(name: string): React.ComponentType<T> | undefined {
    return this.components.get(name) as React.ComponentType<T> | undefined;
  }

  registerAll(components: Record<string, React.ComponentType<any>>) {
    Object.entries(components).forEach(([name, component]) => {
      this.register(name, component);
    });
  }
}

export const componentRegistry = new UIComponentRegistry();

// Standard unique names for core admin components
export const CORE_COMPONENTS = {
  PAGES: {
    LIST: 'gosaz.pages.list',
    DETAIL: 'gosaz.pages.detail',
    FORM: 'gosaz.pages.form',
    DASHBOARD: 'gosaz.pages.dashboard',
  },
  LAYOUT: {
    SIDEBAR: 'gosaz.layout.sidebar',
    HEADER: 'gosaz.layout.header',
    TABS: 'gosaz.layout.tabs',
  },
  WIDGETS: {
    BASE: 'gosaz.widgets.base',
  },
} as const;
