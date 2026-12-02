import React, { useState } from 'react';
import { SplitLayout, SplitCol, View } from '@vkontakte/vkui';
import { LoginPanel } from '../components/LoginPanel';
import { CreateAnalysisPanel } from '../components/CreateAnalysisPanel';

export function App() {
  //if user success 
  const [isLoggedIn, setIsLoggedIn] = useState(false);

  return (
    <SplitLayout>
      <SplitCol>
        <View activePanel={isLoggedIn ? 'main' : 'login'}>
          {isLoggedIn ? (
            <CreateAnalysisPanel id="main" />
          ) : (
            <LoginPanel
              id="login"
              onSuccess={() => setIsLoggedIn(true)}
            />
          )}
        </View>
      </SplitCol>
    </SplitLayout>
  );
}